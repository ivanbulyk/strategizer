// Command vectorstore runs the vector store service: HTTP API on top of a
// file-backed in-memory cosine-similarity index.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	vshttp "github.com/ivanbulyk/strategizer/internal/vectorstore/adapter/in/http"
	"github.com/ivanbulyk/strategizer/internal/vectorstore/adapter/out/persist"
	"github.com/ivanbulyk/strategizer/internal/vectorstore/app"
	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

func main() {
	log := observability.NewLogger(os.Stdout, "vectorstore", config.String("LOG_LEVEL", "info"))

	dataPath := config.String("VECTORSTORE_DATA", "/var/lib/strategizer/vectors.json")
	store, err := persist.New(dataPath)
	if err != nil {
		log.Error("failed to open store", "error", err, "path", dataPath)
		os.Exit(1)
	}
	log.Info("vector store loaded", "path", dataPath, "count", store.Count())

	svc := app.New(store)
	metrics := observability.NewMetrics()

	// Compose the public mux: business endpoints + ops endpoints.
	mux := http.NewServeMux()
	for path, h := range routesOf(vshttp.NewHandler(svc, log).Routes()) {
		mux.Handle(path, h)
	}
	reg := health.NewRegistry()
	reg.Register("store", func(_ context.Context) error {
		// A bound store should always be reachable; this is a placeholder
		// for future deeper health (disk space, snapshot lag, etc).
		return nil
	})
	mux.Handle("GET /healthz", health.LiveHandler())
	mux.Handle("GET /readyz", reg.ReadyHandler())
	mux.Handle("GET /metrics", metrics.Handler())

	handler := httpx.Chain(mux,
		httpx.RequestID(),
		httpx.TraceContext(),
		httpx.Recovery(log),
		httpx.Logging(log),
		httpx.Metrics(metrics),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := httpx.Run(ctx, log, httpx.ServerConfig{
		Addr:            config.String("HTTP_ADDR", ":8083"),
		ReadTimeout:     config.Duration("HTTP_READ_TIMEOUT", 0),
		WriteTimeout:    config.Duration("HTTP_WRITE_TIMEOUT", 0),
		IdleTimeout:     config.Duration("HTTP_IDLE_TIMEOUT", 0),
		ShutdownTimeout: config.Duration("HTTP_SHUTDOWN_TIMEOUT", 0),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

// routesOf is a tiny shim that lets us merge a sub-mux into the main mux
// without exposing the *http.ServeMux's internal route table. We just walk
// our well-known patterns and re-register them. Keeps the cmd file boring.
func routesOf(sub *http.ServeMux) map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v1/vectors":                                  sub,
		"POST /v1/search":                                   sub,
		"DELETE /v1/documents/{clientID}/{documentID}":      sub,
	}
}
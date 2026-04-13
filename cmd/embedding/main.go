// Command embedding runs the embedding service. The provider is selected
// at startup via EMBEDDING_PROVIDER (openai|local). The local provider is
// the default so the dev stack runs without any API keys.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	emhttp "github.com/ivanbulyk/strategizer/internal/embedding/adapter/in/http"
	"github.com/ivanbulyk/strategizer/internal/embedding/adapter/out/provider"
	"github.com/ivanbulyk/strategizer/internal/embedding/app"
	"github.com/ivanbulyk/strategizer/internal/embedding/port"
	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

func main() {
	log := observability.NewLogger(os.Stdout, "embedding", config.String("LOG_LEVEL", "info"))

	var p port.Provider
	switch config.String("EMBEDDING_PROVIDER", "local") {
	case "openai":
		p = provider.NewOpenAI(
			config.String("OPENAI_API_KEY", ""),
			config.String("OPENAI_BASE_URL", ""),
			config.String("OPENAI_EMBEDDING_MODEL", ""),
		)
	default:
		p = provider.NewLocal()
	}
	log.Info("embedding provider initialized", "provider", p.Name(), "default_model", p.DefaultModel())

	svc := app.New(p)
	metrics := observability.NewMetrics()

	mux := http.NewServeMux()
	sub := emhttp.NewHandler(svc, log).Routes()
	mux.Handle("POST /v1/embed", sub)
	reg := health.NewRegistry()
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
		Addr: config.String("HTTP_ADDR", ":8082"),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
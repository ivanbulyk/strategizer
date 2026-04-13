// Command ingestion runs the ingestion service: receive a document, chunk
// it, embed each chunk via the embedding service, and persist via the
// vector store.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	inhttp "github.com/ivanbulyk/strategizer/internal/ingestion/adapter/in/http"
	"github.com/ivanbulyk/strategizer/internal/ingestion/adapter/out/embedding"
	"github.com/ivanbulyk/strategizer/internal/ingestion/adapter/out/vectorstore"
	"github.com/ivanbulyk/strategizer/internal/ingestion/app"
	"github.com/ivanbulyk/strategizer/internal/ingestion/chunker"
	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

func main() {
	log := observability.NewLogger(os.Stdout, "ingestion", config.String("LOG_LEVEL", "info"))

	embedClient := embedding.New(config.String("EMBEDDING_URL", "http://embedding:8082"))
	vsClient := vectorstore.New(config.String("VECTORSTORE_URL", "http://vectorstore:8083"))

	svc := app.New(embedClient, vsClient, chunker.Config{
		Size:    config.Int("CHUNK_SIZE", 800),
		Overlap: config.Int("CHUNK_OVERLAP", 120),
	})

	metrics := observability.NewMetrics()
	mux := http.NewServeMux()
	sub := inhttp.NewHandler(svc, log).Routes()
	mux.Handle("POST /v1/documents", sub)
	mux.Handle("DELETE /v1/documents/{clientID}/{documentID}", sub)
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
		Addr: config.String("HTTP_ADDR", ":8081"),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
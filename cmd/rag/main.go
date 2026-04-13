// Command rag runs the retrieval-augmented-generation service: it owns the
// orchestration of embedding → retrieval → prompt → LLM call. The endpoint
// is the user-facing question answerer for the knowledge workbench.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	raghttp "github.com/ivanbulyk/strategizer/internal/rag/adapter/in/http"
	"github.com/ivanbulyk/strategizer/internal/rag/adapter/out/embedder"
	"github.com/ivanbulyk/strategizer/internal/rag/adapter/out/llm"
	"github.com/ivanbulyk/strategizer/internal/rag/adapter/out/retriever"
	"github.com/ivanbulyk/strategizer/internal/rag/app"
	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

func main() {
	log := observability.NewLogger(os.Stdout, "rag", config.String("LOG_LEVEL", "info"))

	embClient := embedder.New(config.String("EMBEDDING_URL", "http://embedding:8082"))
	retClient := retriever.New(config.String("VECTORSTORE_URL", "http://vectorstore:8083"))
	llmClient := llm.New(config.String("LLM_GATEWAY_URL", "http://llm-gateway:8084"))

	svc := app.New(embClient, retClient, llmClient)
	metrics := observability.NewMetrics()

	mux := http.NewServeMux()
	sub := raghttp.NewHandler(svc, log).Routes()
	mux.Handle("POST /v1/answer", sub)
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
		Addr: config.String("HTTP_ADDR", ":8085"),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
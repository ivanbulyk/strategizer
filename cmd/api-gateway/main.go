// Command api-gateway is the only public entry to the strategizer stack.
// It authenticates the caller, applies a per-key token bucket, and reverse-
// proxies to the appropriate internal service. Internal services do not
// accept public traffic and trust the gateway's enrichment of request id
// and trace context.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/ivanbulyk/strategizer/internal/apigateway"
	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

func main() {
	log := observability.NewLogger(os.Stdout, "api-gateway", config.String("LOG_LEVEL", "info"))

	keys := apigateway.LoadKeysCSV(config.String("API_KEYS", ""))
	if len(keys) == 0 {
		log.Warn("no API keys configured — authentication disabled (dev mode)")
	} else {
		log.Info("api keys loaded", "count", len(keys))
	}

	routes := []apigateway.Route{
		{Prefix: "/v1/documents", Target: config.String("INGESTION_URL", "http://ingestion:8081"), Strip: false},
		{Prefix: "/v1/answer", Target: config.String("RAG_URL", "http://rag:8085"), Strip: false},
		{Prefix: "/v1/providers", Target: config.String("LLM_GATEWAY_URL", "http://llm-gateway:8084"), Strip: false},
	}
	proxy, err := apigateway.NewProxy(log, routes)
	if err != nil {
		log.Error("failed to build proxy", "error", err)
		os.Exit(1)
	}

	rl := apigateway.NewPerKeyRateLimit(
		float64(config.Int("RATE_LIMIT_CAPACITY", 60)),
		float64(config.Int("RATE_LIMIT_REFILL_PER_SEC", 10)),
	)
	metrics := observability.NewMetrics()

	mux := http.NewServeMux()
	// Public routes go through auth + rate limit + proxy.
	mux.Handle("/v1/", apigateway.APIKeyAuth(keys)(rl.Middleware(proxy)))
	// Ops endpoints are unauthenticated and not proxied.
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
		Addr: config.String("HTTP_ADDR", ":8080"),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
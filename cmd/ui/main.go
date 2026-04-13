// Command ui serves the Strategizer web interface: a single-page chat UI
// for querying client knowledge bases, plus a document upload form. It
// proxies API calls to the api-gateway so the browser never handles API
// keys or touches internal services directly.
package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

//go:embed static
var staticFS embed.FS

func main() {
	log := observability.NewLogger(os.Stdout, "ui", config.String("LOG_LEVEL", "info"))

	gatewayURL := config.String("API_GATEWAY_URL", "http://api-gateway:8080")
	apiKey := config.String("API_KEY", "dev-secret-change-me")

	proxy := newAPIProxy(gatewayURL, apiKey, log)

	mux := http.NewServeMux()
	// API proxy: /api/* → api-gateway /v1/*
	mux.Handle("/api/", proxy)
	// Static files: index.html at root
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// Ops endpoints
	mux.Handle("GET /healthz", health.LiveHandler())
	mux.Handle("GET /readyz", health.NewRegistry().ReadyHandler())

	metrics := observability.NewMetrics()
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
		Addr: config.String("HTTP_ADDR", ":8090"),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
// Command llm-gateway runs the multi-provider LLM gateway. Providers are
// registered conditionally based on which API keys are present in the env;
// the local stub is always registered as a fallback so dev stacks work
// out of the box.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	lghttp "github.com/ivanbulyk/strategizer/internal/llmgateway/adapter/in/http"
	"github.com/ivanbulyk/strategizer/internal/llmgateway/adapter/out/provider"
	"github.com/ivanbulyk/strategizer/internal/llmgateway/app"
	"github.com/ivanbulyk/strategizer/pkg/config"
	"github.com/ivanbulyk/strategizer/pkg/health"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

func main() {
	log := observability.NewLogger(os.Stdout, "llm-gateway", config.String("LOG_LEVEL", "info"))

	defaultProvider := config.String("LLM_DEFAULT_PROVIDER", "local")
	reg := provider.NewRegistry(defaultProvider)
	reg.Add(provider.NewLocal())
	if k := config.String("ANTHROPIC_API_KEY", ""); k != "" {
		reg.Add(provider.NewAnthropic(k,
			config.String("ANTHROPIC_BASE_URL", ""),
			config.String("ANTHROPIC_MODEL", "")))
		log.Info("registered provider", "name", "anthropic")
	}
	if k := config.String("OPENAI_API_KEY", ""); k != "" {
		reg.Add(provider.NewOpenAI(k,
			config.String("OPENAI_BASE_URL", ""),
			config.String("OPENAI_CHAT_MODEL", "")))
		log.Info("registered provider", "name", "openai")
	}
	if k := config.String("GEMINI_API_KEY", ""); k != "" {
		reg.Add(provider.NewGemini(k,
			config.String("GEMINI_BASE_URL", ""),
			config.String("GEMINI_MODEL", "")))
		log.Info("registered provider", "name", "gemini")
	}
	log.Info("default provider", "name", defaultProvider)

	svc := app.New(reg)
	metrics := observability.NewMetrics()

	mux := http.NewServeMux()
	sub := lghttp.NewHandler(svc, log).Routes()
	mux.Handle("POST /v1/complete", sub)
	mux.Handle("GET /v1/providers", sub)
	hreg := health.NewRegistry()
	mux.Handle("GET /healthz", health.LiveHandler())
	mux.Handle("GET /readyz", hreg.ReadyHandler())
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
		Addr: config.String("HTTP_ADDR", ":8084"),
	}, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
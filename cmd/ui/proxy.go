package main

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// newAPIProxy returns a handler that proxies /api/* to the api-gateway's
// /v1/*. The API key is injected server-side so the browser never handles
// or exposes it — team members just open the page, no auth prompt needed.
func newAPIProxy(target, apiKey string, log *slog.Logger) http.Handler {
	u, err := url.Parse(target)
	if err != nil {
		log.Error("invalid API_GATEWAY_URL", "error", err)
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "ui: misconfigured gateway URL", http.StatusInternalServerError)
		})
	}

	rp := httputil.NewSingleHostReverseProxy(u)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		// /api/answer  → /v1/answer
		// /api/documents → /v1/documents
		req.URL.Path = "/v1" + strings.TrimPrefix(req.URL.Path, "/api")
		req.URL.RawPath = ""
		req.Host = u.Host
		req.Header.Set("X-API-Key", apiKey)
	}
	rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.ErrorContext(r.Context(), "api proxy error", "error", err)
		http.Error(w, `{"error":"api gateway unavailable"}`, http.StatusBadGateway)
	}
	return rp
}
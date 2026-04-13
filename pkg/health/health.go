// Package health exposes /healthz (liveness) and /readyz (readiness)
// handlers. Liveness is always 200 once the process is up; readiness runs
// each registered Check and fails the response if any check returns an
// error. Kubernetes uses these to decide when to restart vs route traffic.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Check is a single readiness probe — usually a ping to a downstream.
type Check func(context.Context) error

// Registry holds the readiness checks for one service.
type Registry struct {
	mu     sync.RWMutex
	checks map[string]Check
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{checks: map[string]Check{}} }

// Register adds (or replaces) a named check.
func (r *Registry) Register(name string, c Check) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checks[name] = c
}

// LiveHandler always returns 200 — the process is alive if it can serve.
func LiveHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

// ReadyHandler runs all checks with a per-request timeout and reports the
// per-check result. Any failure flips the overall status to "fail" and
// returns 503 so a load balancer stops routing.
func (r *Registry) ReadyHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()

		r.mu.RLock()
		results := make(map[string]string, len(r.checks))
		ok := true
		for name, c := range r.checks {
			if err := c(ctx); err != nil {
				results[name] = "fail: " + err.Error()
				ok = false
			} else {
				results[name] = "ok"
			}
		}
		r.mu.RUnlock()

		w.Header().Set("Content-Type", "application/json")
		status := "ok"
		if !ok {
			status = "fail"
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": status,
			"checks": results,
		})
	}
}
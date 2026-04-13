// Package apigateway is the public-facing entry. It enforces the only
// auth boundary in Phase 1: an API key checked against an in-memory set
// loaded at startup. Internal services trust the gateway and do not
// re-check — they live on the cluster network and never face the public
// internet.
package apigateway

import (
	"net/http"
	"strings"
)

// APIKeyAuth is middleware that requires X-API-Key (or "Authorization:
// Bearer <key>") to be in the configured set. Empty set disables auth —
// useful for local dev only.
func APIKeyAuth(keys map[string]string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(keys) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			key := r.Header.Get("X-API-Key")
			if key == "" {
				if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
					key = strings.TrimPrefix(h, "Bearer ")
				}
			}
			if _, ok := keys[key]; !ok {
				w.Header().Set("WWW-Authenticate", `ApiKey realm="strategizer"`)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// LoadKeysCSV parses a CSV string of "name:key" pairs into a key→name map.
// The name is what the gateway logs (so we never log the secret) and what
// the rate limiter scopes per-tenant.
func LoadKeysCSV(csv string) map[string]string {
	out := map[string]string{}
	if csv == "" {
		return out
	}
	for _, pair := range strings.Split(csv, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, ":", 2)
		if len(parts) != 2 {
			continue
		}
		name, key := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		if key == "" {
			continue
		}
		out[key] = name
	}
	return out
}
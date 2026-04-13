package httpx

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/ivanbulyk/strategizer/pkg/idgen"
	"github.com/ivanbulyk/strategizer/pkg/observability"
)

// Middleware is the standard HTTP middleware shape.
type Middleware func(http.Handler) http.Handler

// Chain composes middlewares left-to-right: Chain(a, b, c) wraps the
// handler so that requests flow a → b → c → handler.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// RequestID injects an X-Request-ID. If the client supplied one we trust
// it (useful for cross-service correlation set by api-gateway).
func RequestID() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get("X-Request-ID")
			if id == "" {
				id = idgen.New()
			}
			ctx := observability.WithRequestID(r.Context(), id)
			w.Header().Set("X-Request-ID", id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// TraceContext extracts (or creates) the W3C trace context for this request.
func TraceContext() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			trace, span := observability.ExtractTraceparent(r.Header)
			ctx := observability.WithTraceIDs(r.Context(), trace, span)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Recovery converts panics into 500s and logs the stack so a single bad
// handler can never take down the process.
func Recovery(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rv := recover(); rv != nil {
					log.ErrorContext(r.Context(), "panic in handler",
						"panic", rv,
						"stack", string(debug.Stack()))
					http.Error(w, "internal error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// Logging emits one structured access log per request after the handler
// returns. status_code, duration_ms, route, and the request id are always
// included so a single grep on a request id pulls the entire trace.
func Logging(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)
			log.InfoContext(r.Context(), "http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rw.status,
				"bytes", rw.bytes,
				"duration_ms", time.Since(start).Milliseconds(),
				"remote", r.RemoteAddr,
			)
		})
	}
}

// Metrics records request count and duration histograms. The route label
// is the URL path verbatim — fine for low-cardinality APIs; if endpoints
// embed ids, switch to a route template.
func Metrics(m *observability.Metrics) Middleware {
	reqs := m.NewCounter("http_requests_total", "HTTP requests by method/route/status", "method", "route", "status")
	dur := m.NewHistogram("http_request_duration_seconds", "HTTP request duration", nil, "method", "route")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)
			dur.Observe(time.Since(start).Seconds(), r.Method, r.URL.Path)
			reqs.Inc(r.Method, r.URL.Path, strconv.Itoa(rw.status))
		})
	}
}

// statusWriter captures the status code and byte count for the access log.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}
package apigateway

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/ivanbulyk/strategizer/pkg/observability"
)

// Route maps a public URL prefix to an internal target. Strip controls
// whether the prefix is removed before forwarding (usually yes).
type Route struct {
	Prefix string
	Target string // base URL of the upstream service
	Strip  bool
}

// NewProxy returns a single http.Handler that fans out to the configured
// routes via httputil.ReverseProxy. We deliberately use stdlib's reverse
// proxy rather than rolling our own — it handles hop-by-hop headers,
// connection pooling, and HTTP/2 correctly.
func NewProxy(log *slog.Logger, routes []Route) (http.Handler, error) {
	mux := http.NewServeMux()
	for _, rt := range routes {
		target, err := url.Parse(rt.Target)
		if err != nil {
			return nil, err
		}
		rp := httputil.NewSingleHostReverseProxy(target)

		// Re-write the request before sending it upstream so the prefix is
		// optionally stripped and trace context propagates.
		origDirector := rp.Director
		prefix := rt.Prefix
		strip := rt.Strip
		rp.Director = func(req *http.Request) {
			origDirector(req)
			if strip && strings.HasPrefix(req.URL.Path, prefix) {
				req.URL.Path = strings.TrimPrefix(req.URL.Path, prefix)
				if !strings.HasPrefix(req.URL.Path, "/") {
					req.URL.Path = "/" + req.URL.Path
				}
			}
			req.Host = target.Host
			if id := observability.RequestID(req.Context()); id != "" {
				req.Header.Set("X-Request-ID", id)
			}
			if t, s := observability.TraceIDs(req.Context()); t != "" {
				observability.InjectTraceparent(req.Header, t, s)
			}
		}
		rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			log.ErrorContext(r.Context(), "upstream proxy error",
				"error", err, "prefix", prefix, "target", target.String())
			http.Error(w, "upstream unavailable", http.StatusBadGateway)
		}
		// ServeMux requires a trailing slash for prefix matching.
		mountPrefix := prefix
		if !strings.HasSuffix(mountPrefix, "/") {
			mountPrefix += "/"
		}
		mux.Handle(mountPrefix, rp)
		// Also serve the bare prefix (no trailing slash) so /v1/answer works.
		mux.Handle(prefix, rp)
	}
	return mux, nil
}
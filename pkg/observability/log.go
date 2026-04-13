// Package observability bundles logging, metrics, and W3C trace context.
// All three are designed to interoperate: a single context carries the
// request id, trace id, and span id, and the logger automatically pulls
// them out so log lines, metrics labels, and traces all line up.
package observability

import (
	"context"
	"io"
	"log/slog"
	"os"
)

type ctxKey int

const (
	ctxKeyRequestID ctxKey = iota
	ctxKeyTraceID
	ctxKeySpanID
)

// WithRequestID returns a context carrying the given request id.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyRequestID, id)
}

// RequestID extracts the request id, or "" if absent.
func RequestID(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyRequestID).(string); ok {
		return v
	}
	return ""
}

// WithTraceIDs stores the trace and span ids on the context.
func WithTraceIDs(ctx context.Context, trace, span string) context.Context {
	ctx = context.WithValue(ctx, ctxKeyTraceID, trace)
	ctx = context.WithValue(ctx, ctxKeySpanID, span)
	return ctx
}

// TraceIDs extracts the trace and span ids from the context.
func TraceIDs(ctx context.Context) (trace, span string) {
	t, _ := ctx.Value(ctxKeyTraceID).(string)
	s, _ := ctx.Value(ctxKeySpanID).(string)
	return t, s
}

// NewLogger constructs a slog.Logger that writes JSON to w. service is
// attached to every record so log shippers can split by service without
// inspecting the source field.
func NewLogger(w io.Writer, service, level string) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	lvl := slog.LevelInfo
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:     lvl,
		AddSource: false,
	})
	return slog.New(&contextHandler{Handler: h}).With("service", service)
}

// contextHandler enriches every log record with request_id / trace_id /
// span_id when they are present on the context. Without this wrapper, every
// log call site would need to manually pluck these values out.
type contextHandler struct{ slog.Handler }

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	if t, s := TraceIDs(ctx); t != "" {
		r.AddAttrs(slog.String("trace_id", t), slog.String("span_id", s))
	}
	return h.Handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}
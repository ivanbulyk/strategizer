package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

// W3C trace-context: https://www.w3.org/TR/trace-context/
//
// We implement just enough to propagate identifiers across HTTP boundaries
// and surface them in logs. Spans are not exported anywhere — adding an
// OTLP exporter would mean pulling in protobuf, and Phase 1 doesn't need
// distributed waterfalls yet. The wire format is forward-compatible: when we
// later plug in an exporter, every service is already producing the right
// header values.

const traceparentHeader = "traceparent"

// NewTraceID returns a 32-char hex string (16 random bytes).
func NewTraceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// NewSpanID returns a 16-char hex string (8 random bytes).
func NewSpanID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// ExtractTraceparent reads the W3C traceparent header and returns the trace
// and span ids it contains. If the header is missing or malformed, fresh ids
// are returned so callers always get a usable pair.
func ExtractTraceparent(h http.Header) (trace, span string) {
	v := h.Get(traceparentHeader)
	if v == "" {
		return NewTraceID(), NewSpanID()
	}
	// version-traceid-parentid-flags
	parts := strings.Split(v, "-")
	if len(parts) != 4 || len(parts[1]) != 32 || len(parts[2]) != 16 {
		return NewTraceID(), NewSpanID()
	}
	return parts[1], NewSpanID() // child span, parent supplied via parts[2]
}

// InjectTraceparent writes the W3C header onto an outgoing request.
func InjectTraceparent(h http.Header, trace, span string) {
	h.Set(traceparentHeader, "00-"+trace+"-"+span+"-01")
}

// StartSpan returns a new context carrying a fresh span id while keeping
// the existing trace id. The returned end func is a no-op today but exists
// so call sites are already shaped for future exporting.
func StartSpan(ctx context.Context, _ string) (context.Context, func()) {
	trace, _ := TraceIDs(ctx)
	if trace == "" {
		trace = NewTraceID()
	}
	ctx = WithTraceIDs(ctx, trace, NewSpanID())
	return ctx, func() {}
}
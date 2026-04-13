package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ivanbulyk/strategizer/pkg/observability"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

// Client is a thin wrapper around http.Client that:
//   - propagates W3C trace context on every outbound request
//   - retries idempotent failures with backoff
//   - fast-fails when its circuit breaker is open
//
// Each call site builds its own Client so the breaker scope matches the
// upstream it protects (one breaker per provider, not one global breaker).
type Client struct {
	http   *http.Client
	cb     *resilience.CircuitBreaker
	retry  resilience.RetryConfig
}

// NewClient builds a Client with reasonable timeouts. cb may be nil to
// disable breaker behavior; retry zero-value disables retry.
func NewClient(timeout time.Duration, cb *resilience.CircuitBreaker, retry resilience.RetryConfig) *Client {
	return &Client{
		http:  &http.Client{Timeout: timeout},
		cb:    cb,
		retry: retry,
	}
}

// HTTPError is returned when the upstream replies with a non-2xx status.
// Bytes carries the (truncated) body so callers can surface useful errors.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("http %d: %s", e.Status, e.Body)
}

// DoJSON sends a JSON request and decodes a JSON response. The path is the
// canonical convenience for the JSON-only RPC style we use between services.
//
// out may be nil to discard the body.
func (c *Client) DoJSON(ctx context.Context, method, url string, in, out any, headers map[string]string) error {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		body = bytes.NewReader(buf)
	}

	doOnce := func(ctx context.Context) error {
		req, reqErr := http.NewRequestWithContext(ctx, method, url, body)
		if reqErr != nil {
			return resilience.Permanent{Err: reqErr}
		}
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		// Propagate request id and trace context outward.
		if id := observability.RequestID(ctx); id != "" {
			req.Header.Set("X-Request-ID", id)
		}
		if t, s := observability.TraceIDs(ctx); t != "" {
			observability.InjectTraceparent(req.Header, t, s)
		}

		var resp *http.Response
		fire := func() error {
			r, doErr := c.http.Do(req)
			if doErr != nil {
				return doErr
			}
			resp = r
			return nil
		}
		var fireErr error
		if c.cb != nil {
			fireErr = c.cb.Do(fire)
		} else {
			fireErr = fire()
		}
		if fireErr != nil {
			return fireErr
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
			httpErr := &HTTPError{Status: resp.StatusCode, Body: string(b)}
			// 4xx (except 408/429) is permanent — retrying won't help.
			if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
				resp.StatusCode != http.StatusRequestTimeout &&
				resp.StatusCode != http.StatusTooManyRequests {
				return resilience.Permanent{Err: httpErr}
			}
			return httpErr
		}
		if out != nil {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				return fmt.Errorf("decode response: %w", err)
			}
		}
		return nil
	}

	if c.retry.MaxAttempts > 0 {
		return resilience.Do(ctx, c.retry, doOnce)
	}
	return doOnce(ctx)
}
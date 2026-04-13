package resilience

import (
	"context"
	"errors"
	"math/rand"
	"time"
)

// RetryConfig describes a capped exponential backoff with jitter.
type RetryConfig struct {
	MaxAttempts int           // total attempts including the first
	BaseDelay   time.Duration // initial backoff
	MaxDelay    time.Duration // backoff is clamped to this
	Jitter      float64       // 0..1, fraction of the delay randomized
}

// DefaultRetry is sensible for outbound HTTP to LLM providers, which often
// throttle for ~1s. Override per-call site as needed.
var DefaultRetry = RetryConfig{
	MaxAttempts: 4,
	BaseDelay:   200 * time.Millisecond,
	MaxDelay:    5 * time.Second,
	Jitter:      0.3,
}

// Permanent wraps an error so retry stops trying. Use this for client
// errors (4xx) where retrying cannot succeed.
type Permanent struct{ Err error }

func (p Permanent) Error() string { return p.Err.Error() }
func (p Permanent) Unwrap() error { return p.Err }

// IsPermanent reports whether the error chain contains a Permanent marker.
func IsPermanent(err error) bool {
	var p Permanent
	return errors.As(err, &p)
}

// Do calls fn up to cfg.MaxAttempts times, sleeping with capped exponential
// backoff between attempts. It returns immediately on success, on permanent
// error, or when ctx is canceled.
func Do(ctx context.Context, cfg RetryConfig, fn func(ctx context.Context) error) error {
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 1
	}
	var err error
	delay := cfg.BaseDelay
	for attempt := 0; attempt < cfg.MaxAttempts; attempt++ {
		if err = fn(ctx); err == nil {
			return nil
		}
		if IsPermanent(err) {
			return err
		}
		if attempt == cfg.MaxAttempts-1 {
			break
		}
		sleep := jittered(delay, cfg.Jitter)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(sleep):
		}
		delay *= 2
		if cfg.MaxDelay > 0 && delay > cfg.MaxDelay {
			delay = cfg.MaxDelay
		}
	}
	return err
}

func jittered(d time.Duration, frac float64) time.Duration {
	if frac <= 0 {
		return d
	}
	if frac > 1 {
		frac = 1
	}
	delta := float64(d) * frac
	// Symmetric jitter: [d-delta, d+delta]. crypto/rand would be overkill.
	return time.Duration(float64(d) - delta + 2*delta*rand.Float64()) //nolint:gosec
}
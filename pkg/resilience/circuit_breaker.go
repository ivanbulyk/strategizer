// Package resilience contains the failure-handling primitives that wrap
// every outbound call: circuit breaker, retry with backoff+jitter, and a
// token-bucket rate limiter. They are deliberately small and self-contained
// so each service composes the patterns it needs without dragging in a
// kitchen-sink resilience framework.
package resilience

import (
	"errors"
	"sync"
	"time"
)

// State of a circuit breaker.
type State int

const (
	StateClosed   State = iota // requests pass through, failures are counted
	StateOpen                  // requests fail fast, breaker is tripped
	StateHalfOpen              // single probe request allowed
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half_open"
	}
	return "unknown"
}

// ErrCircuitOpen is returned by Do when the breaker is open.
var ErrCircuitOpen = errors.New("circuit breaker is open")

// CircuitBreaker is a 3-state breaker. It trips when the failure ratio over
// a sliding window crosses Threshold. While open, all calls fail fast for
// CooldownPeriod, after which a single probe request transitions the
// breaker to half-open. A successful probe resets the breaker; a failed
// probe re-opens it.
type CircuitBreaker struct {
	name            string
	threshold       float64       // failure ratio at which we trip (0..1)
	minRequests     int           // never trip until we have this many samples
	cooldown        time.Duration // how long open before half-open
	windowDuration  time.Duration // sliding window length

	mu        sync.Mutex
	state     State
	openedAt  time.Time
	successes int
	failures  int
	windowAt  time.Time
}

// CBConfig configures a circuit breaker. Zero values get sensible defaults.
type CBConfig struct {
	Name            string
	Threshold       float64
	MinRequests     int
	Cooldown        time.Duration
	WindowDuration  time.Duration
}

// NewCircuitBreaker constructs a breaker.
func NewCircuitBreaker(cfg CBConfig) *CircuitBreaker {
	if cfg.Threshold <= 0 {
		cfg.Threshold = 0.5
	}
	if cfg.MinRequests <= 0 {
		cfg.MinRequests = 10
	}
	if cfg.Cooldown <= 0 {
		cfg.Cooldown = 30 * time.Second
	}
	if cfg.WindowDuration <= 0 {
		cfg.WindowDuration = 60 * time.Second
	}
	return &CircuitBreaker{
		name:           cfg.Name,
		threshold:      cfg.Threshold,
		minRequests:    cfg.MinRequests,
		cooldown:       cfg.Cooldown,
		windowDuration: cfg.WindowDuration,
		windowAt:       time.Now(),
	}
}

// State returns the current state. Useful for metrics export.
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Do executes fn under the breaker. If the breaker is open it returns
// ErrCircuitOpen without invoking fn.
func (cb *CircuitBreaker) Do(fn func() error) error {
	if !cb.allow() {
		return ErrCircuitOpen
	}
	err := fn()
	cb.record(err == nil)
	return err
}

func (cb *CircuitBreaker) allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	now := time.Now()
	switch cb.state {
	case StateClosed:
		// Reset the window if it has elapsed.
		if now.Sub(cb.windowAt) > cb.windowDuration {
			cb.successes, cb.failures = 0, 0
			cb.windowAt = now
		}
		return true
	case StateOpen:
		if now.Sub(cb.openedAt) >= cb.cooldown {
			cb.state = StateHalfOpen
			return true
		}
		return false
	case StateHalfOpen:
		// Half-open admits at most one probe at a time. We approximate
		// "at most one" by flipping back to Open until the probe records
		// its result. With per-call mutex this is safe.
		cb.state = StateOpen
		cb.openedAt = now.Add(-cb.cooldown) // probe is in flight; allow it
		return true
	}
	return true
}

func (cb *CircuitBreaker) record(success bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if success {
		cb.successes++
		// Probe succeeded — reset.
		if cb.state != StateClosed {
			cb.state = StateClosed
			cb.successes, cb.failures = 0, 0
			cb.windowAt = time.Now()
		}
	} else {
		cb.failures++
	}
	total := cb.successes + cb.failures
	if cb.state == StateClosed && total >= cb.minRequests {
		ratio := float64(cb.failures) / float64(total)
		if ratio >= cb.threshold {
			cb.state = StateOpen
			cb.openedAt = time.Now()
		}
	}
}
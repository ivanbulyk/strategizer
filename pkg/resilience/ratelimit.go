package resilience

import (
	"sync"
	"time"
)

// TokenBucket is a classic rate limiter: tokens regenerate at rate
// refillPerSec up to a maximum of capacity, and Allow consumes one. It is
// safe for concurrent use.
type TokenBucket struct {
	mu          sync.Mutex
	capacity    float64
	tokens      float64
	refillRate  float64 // tokens per second
	lastRefill  time.Time
}

// NewTokenBucket builds a bucket that starts full.
func NewTokenBucket(capacity, refillPerSec float64) *TokenBucket {
	return &TokenBucket{
		capacity:   capacity,
		tokens:     capacity,
		refillRate: refillPerSec,
		lastRefill: time.Now(),
	}
}

// Allow consumes a token if one is available, returning true. It does not
// block — callers decide whether to drop, queue, or shed.
func (b *TokenBucket) Allow() bool { return b.AllowN(1) }

// AllowN consumes n tokens.
func (b *TokenBucket) AllowN(n float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * b.refillRate
	if b.tokens > b.capacity {
		b.tokens = b.capacity
	}
	b.lastRefill = now
	if b.tokens >= n {
		b.tokens -= n
		return true
	}
	return false
}
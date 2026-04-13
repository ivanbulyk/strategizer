package apigateway

import (
	"net/http"
	"sync"

	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

// PerKeyRateLimit applies one token bucket per API key. Default fall-back
// uses the remote address — fine for unauthenticated dev mode.
type PerKeyRateLimit struct {
	mu       sync.Mutex
	buckets  map[string]*resilience.TokenBucket
	capacity float64
	refill   float64
}

func NewPerKeyRateLimit(capacity, refillPerSec float64) *PerKeyRateLimit {
	return &PerKeyRateLimit{
		buckets:  map[string]*resilience.TokenBucket{},
		capacity: capacity,
		refill:   refillPerSec,
	}
}

// Middleware returns the http.Handler wrapper. The 429 response includes
// no Retry-After header today — adding one would mean exposing the bucket's
// internal state, which is fine but not yet needed by any client.
func (p *PerKeyRateLimit) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			key = r.RemoteAddr
		}
		b := p.bucket(key)
		if !b.Allow() {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (p *PerKeyRateLimit) bucket(key string) *resilience.TokenBucket {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, ok := p.buckets[key]
	if !ok {
		b = resilience.NewTokenBucket(p.capacity, p.refill)
		p.buckets[key] = b
	}
	return b
}
package resilience

import (
	"errors"
	"testing"
	"time"
)

func TestCircuitBreakerTripsAndRecovers(t *testing.T) {
	cb := NewCircuitBreaker(CBConfig{
		Name:           "test",
		Threshold:      0.5,
		MinRequests:    4,
		Cooldown:       50 * time.Millisecond,
		WindowDuration: 1 * time.Second,
	})

	// Record enough failures to trip.
	boom := errors.New("boom")
	for i := 0; i < 4; i++ {
		_ = cb.Do(func() error { return boom })
	}
	if cb.State() != StateOpen {
		t.Fatalf("expected open after failures, got %v", cb.State())
	}
	// While open, fast-fail.
	if err := cb.Do(func() error { return nil }); !errors.Is(err, ErrCircuitOpen) {
		t.Errorf("open: expected ErrCircuitOpen, got %v", err)
	}

	// Wait out the cooldown then a successful probe should reset.
	time.Sleep(60 * time.Millisecond)
	if err := cb.Do(func() error { return nil }); err != nil {
		t.Errorf("probe should succeed: %v", err)
	}
	if cb.State() != StateClosed {
		t.Errorf("expected closed after probe, got %v", cb.State())
	}
}
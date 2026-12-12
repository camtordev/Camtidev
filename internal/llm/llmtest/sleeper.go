package llmtest

import (
	"context"
	"sync"
	"time"
)

// Sleeper records the waits requested by the gateway and returns at once.
type Sleeper struct {
	mu    sync.Mutex
	waits []time.Duration
}

// Sleep records d; it only fails when ctx is already done.
func (s *Sleeper) Sleep(ctx context.Context, d time.Duration) error {
	s.mu.Lock()
	s.waits = append(s.waits, d)
	s.mu.Unlock()
	return ctx.Err()
}

// Waits returns the recorded waits in order.
func (s *Sleeper) Waits() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.waits...)
}

// FixedRand is a jitter source that always returns the same value in [0, 1).
type FixedRand float64

// Float64 returns the fixed value.
func (r FixedRand) Float64() float64 { return float64(r) }

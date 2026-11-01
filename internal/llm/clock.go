package llm

import (
	"context"
	"math/rand/v2"
	"time"
)

// SystemClock is the real clock.
type SystemClock struct{}

// Now returns time.Now.
func (SystemClock) Now() time.Time { return time.Now() }

// After returns time.After(d).
func (SystemClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// ClockSleeper sleeps on a Clock, honoring cancellation.
type ClockSleeper struct {
	Clock Clock
}

// Sleep waits for d or until ctx is done.
func (s ClockSleeper) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.Clock.After(d):
		return nil
	}
}

// systemRand is the default jitter source.
type systemRand struct{}

func (systemRand) Float64() float64 { return rand.Float64() }

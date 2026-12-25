package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrUnhealthy reports a system that gave no answer below 500 within the timeout (CA-EJE-06.2).
var ErrUnhealthy = errors.New("sandbox: health check failed")

// Clock tells the time and waits. Tests inject a controllable clock.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
	// Sleep waits d or until ctx ends.
	Sleep(ctx context.Context, d time.Duration) error
}

// SystemClock is the Clock of the system.
type SystemClock struct{}

// Now returns time.Now().
func (SystemClock) Now() time.Time { return time.Now() }

// Sleep waits d or until ctx ends.
func (SystemClock) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("sandbox: wait: %w", ctx.Err())
	case <-t.C:
		return nil
	}
}

// Checker polls a health URL.
type Checker struct {
	// Client sends the requests; nil means a client with a 5 s timeout.
	Client *http.Client
	// Clock measures the timeout and waits between attempts; nil means SystemClock.
	Clock Clock
	// Interval is the wait between attempts; 0 means 2 s.
	Interval time.Duration
}

// Wait polls url until it answers with a status below 500 or timeout passes. alive, when not nil,
// is called after each failed attempt; its error stops the wait early (a container that exited).
func (c Checker) Wait(ctx context.Context, url string, timeout time.Duration, alive func(context.Context) error) error {
	client, clock, interval := c.Client, c.Clock, c.Interval
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	if clock == nil {
		clock = SystemClock{}
	}
	if interval == 0 {
		interval = 2 * time.Second
	}
	deadline := clock.Now().Add(timeout)
	var last string
	for {
		status, err := probe(ctx, client, url)
		switch {
		case err != nil:
			last = err.Error()
		case status < http.StatusInternalServerError:
			return nil
		default:
			last = fmt.Sprintf("HTTP %d", status)
		}
		if alive != nil {
			if err := alive(ctx); err != nil {
				return fmt.Errorf("%w: %s: %w", ErrUnhealthy, url, err)
			}
		}
		if !clock.Now().Before(deadline) {
			return fmt.Errorf("%w: %s did not answer below 500 in %s: %s", ErrUnhealthy, url, timeout, last)
		}
		if err := clock.Sleep(ctx, interval); err != nil {
			return err
		}
	}
}

func probe(ctx context.Context, client *http.Client, url string) (int, error) {
	a, err := look(ctx, client, url)
	return a.status, err
}

// answer is what an address says: its status, and whether it has a body.
type answer struct {
	status int
	body   bool
}

func look(ctx context.Context, client *http.Client, url string) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return answer{}, fmt.Errorf("sandbox: health request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("sandbox: health request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	n, _ := io.ReadFull(resp.Body, make([]byte, 1))
	return answer{status: resp.StatusCode, body: n > 0}, nil
}

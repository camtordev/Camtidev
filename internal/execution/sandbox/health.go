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
	return c.WaitBusy(ctx, url, timeout, alive, nil)
}

// maxExtraWait is the most that a start that is still working waits after its timeout.
const maxExtraWait = 5 * time.Minute

// WaitBusy is Wait for an application that may take longer than the timeout to start (E-120): when the timeout passes
// and busy says that it is still working, as a process that writes in its log, it waits once more, as long as the
// timeout and at most maxExtraWait. busy may be nil.
func (c Checker) WaitBusy(ctx context.Context, url string, timeout time.Duration, alive func(context.Context) error,
	busy func(context.Context) bool) error {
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
	more := extraWait{busy: busy, wait: min(timeout, maxExtraWait), near: 2 * interval}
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
		deadline = more.next(ctx, clock.Now(), deadline)
		if !clock.Now().Before(deadline) {
			return fmt.Errorf("%w: %s did not answer below 500 in %s: %s", ErrUnhealthy, url, timeout, last)
		}
		if err := clock.Sleep(ctx, interval); err != nil {
			return err
		}
	}
}

// extraWait is the one more wait of a start that is still working.
type extraWait struct {
	busy             func(context.Context) bool
	wait, near       time.Duration
	extended, active bool
}

// next returns the deadline: the same, or a later one when the start is still working at it. It asks busy only near
// the deadline, since busy reads the log.
func (e *extraWait) next(ctx context.Context, now, deadline time.Time) time.Time {
	if e.busy == nil || e.extended || now.Before(deadline.Add(-e.near)) {
		return deadline
	}
	e.active = e.busy(ctx)
	if now.Before(deadline) || !e.active {
		return deadline
	}
	e.extended = true
	return deadline.Add(e.wait)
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
	resp, err := following(client).Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("sandbox: health request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	n, _ := io.ReadFull(resp.Body, make([]byte, 1))
	return answer{status: resp.StatusCode, body: n > 0}, nil
}

// maxRedirects is how many times an address of the application may send to another one.
const maxRedirects = 5

// following returns a client that follows the redirections of an application only inside it. One that sends to a fixed
// address, as localhost:3000, or that goes round while it has no data has already answered: what is there after is not
// a question of whether it runs (invenstock, kuro-wiki). A redirection to a page that fails still counts as a failure.
func following(client *http.Client) *http.Client {
	if client.CheckRedirect != nil {
		return client
	}
	own := *client
	own.CheckRedirect = func(next *http.Request, before []*http.Request) error {
		if next.URL.Host != before[0].URL.Host || len(before) > maxRedirects {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return &own
}

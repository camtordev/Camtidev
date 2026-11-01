package sandbox_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/execution/sandbox"
)

func statusServer(t *testing.T, statuses ...int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := int(calls.Add(1)) - 1
		if n >= len(statuses) {
			n = len(statuses) - 1
		}
		w.WriteHeader(statuses[n])
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

// TestEJE06_HealthActiveOnlyAfterValidAnswer: 5xx answers keep waiting; the first answer below 500
// (here a 404) makes the system active (CA-EJE-06.2).
func TestEJE06_HealthActiveOnlyAfterValidAnswer(t *testing.T) {
	srv, calls := statusServer(t, 502, 503, 404)
	clock := executiontest.NewClock(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	c := sandbox.Checker{Clock: clock, Interval: time.Second}
	require.NoError(t, c.Wait(context.Background(), srv.URL+"/login", time.Minute, nil))
	assert.EqualValues(t, 3, calls.Load())
	assert.Len(t, clock.Sleeps, 2)
}

func TestEJE06_HealthTimeout(t *testing.T) {
	srv, _ := statusServer(t, 500)
	clock := executiontest.NewClock(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	c := sandbox.Checker{Clock: clock, Interval: 10 * time.Second}
	err := c.Wait(context.Background(), srv.URL, time.Minute, nil)
	require.ErrorIs(t, err, sandbox.ErrUnhealthy)
	assert.Contains(t, err.Error(), "HTTP 500")
	assert.Len(t, clock.Sleeps, 6, "attempts every 10 s during 60 s")
}

func TestHealthStopsWhenContainerExits(t *testing.T) {
	srv, _ := statusServer(t, 503)
	clock := executiontest.NewClock(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	exited := errors.New("container app exited")
	err := sandbox.Checker{Clock: clock}.Wait(context.Background(), srv.URL, time.Hour,
		func(context.Context) error { return exited })
	require.ErrorIs(t, err, sandbox.ErrUnhealthy)
	require.ErrorIs(t, err, exited)
	assert.Empty(t, clock.Sleeps)
}

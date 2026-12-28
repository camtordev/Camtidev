package sandbox_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-06 (E-120): a start that is still writing in its log when the timeout passes gets one more wait, as long as
// the timeout; one that is quiet does not, and the extra wait comes once.
func TestEJE06_StartThatIsStillWorking(t *testing.T) {
	for name, c := range map[string]struct {
		busy   bool
		sleeps int
	}{"writing": {true, 12}, "quiet": {false, 6}} {
		srv, _ := statusServer(t, 503)
		clock := executiontest.NewClock(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
		checker := sandbox.Checker{Clock: clock, Interval: 10 * time.Second}
		asked := 0
		err := checker.WaitBusy(context.Background(), srv.URL, time.Minute, nil,
			func(context.Context) bool { asked++; return c.busy })
		require.ErrorIs(t, err, sandbox.ErrUnhealthy, name)
		assert.Len(t, clock.Sleeps, c.sleeps, name)
		assert.Positive(t, asked, name)
	}
}

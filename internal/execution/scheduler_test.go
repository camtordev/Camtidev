package execution

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

type recordingCommander struct {
	mu   sync.Mutex
	cmds []sandbox.Cmd
}

func (r *recordingCommander) Run(_ context.Context, c sandbox.Cmd) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cmds = append(r.cmds, c)
	return "", nil
}

func (r *recordingCommander) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.cmds)
}

// The engine runs the scheduler of the recipe on the injected clock and stops it with the system (D-05).
func TestSchedulerFollowsTheSystem(t *testing.T) {
	clock := executiontest.NewTickClock(time.Now())
	cmd := &recordingCommander{}
	e := &Engine{deps: Deps{TickClock: clock, Commander: cmd}}
	sys := &System{Project: "p", cmd: cmd}
	rc := recipe.Recipe{Scheduler: &recipe.Scheduler{Component: "app", Command: "php artisan schedule:run"}}

	e.startScheduler(context.Background(), sys, rc)
	e.startScheduler(context.Background(), sys, rc) // a second call does not start a second scheduler
	require.Eventually(t, func() bool { return clock.Pending() == 1 }, time.Second, time.Millisecond)
	clock.Advance(time.Minute)
	require.Eventually(t, func() bool { return cmd.count() == 1 }, time.Second, time.Millisecond)
	assert.Contains(t, cmd.cmds[0].Args, "php artisan schedule:run")

	require.NoError(t, e.Stop(context.Background(), sys))
	before := cmd.count()
	clock.Advance(time.Minute)
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, before, cmd.count(), "no tick after Stop")
}

package sandbox_test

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

type execLog struct {
	mu    sync.Mutex
	calls [][]string
}

func (l *execLog) exec(_ context.Context, component string, _ map[string]string, cmd ...string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, append([]string{component}, cmd...))
	return "", nil
}

func (l *execLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.calls)
}

// T-EJE-07.2 (U): advancing the controllable clock one minute makes the scheduler run its command, once per tick.
func TestEJE07_2_SchedulerRunsOnEachTick(t *testing.T) {
	clock := executiontest.NewTickClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	log := &execLog{}
	s := &sandbox.Scheduler{Component: "app", Command: "php artisan schedule:run", Exec: log.exec, Clock: clock}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	require.Eventually(t, func() bool { return clock.Pending() == 1 }, time.Second, time.Millisecond)
	assert.Zero(t, log.count(), "nothing runs before the minute")
	clock.Advance(59 * time.Second)
	assert.Zero(t, log.count())
	clock.Advance(time.Second)
	require.Eventually(t, func() bool { return log.count() == 1 }, time.Second, time.Millisecond)
	assert.Equal(t, []string{"app", "sh", "-c", "php artisan schedule:run"}, log.calls[0])

	require.Eventually(t, func() bool { return clock.Pending() == 1 }, time.Second, time.Millisecond)
	clock.Advance(time.Minute)
	require.Eventually(t, func() bool { return log.count() == 2 }, time.Second, time.Millisecond)
	cancel()
	<-done
}

// A background process becomes a service with the image of its component, its own command and a restart policy.
func TestEJE07_1_ProcessIsAServiceOfTheComponentImage(t *testing.T) {
	rc := recipe.Recipe{Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Port: 8000, Image: "bunji/x-app:latest"}},
		Services:   []recipe.Service{{Name: "db", Image: "mysql@sha256:abc"}},
		Processes:  []recipe.Process{{Name: "proc-queue", Component: "app", Command: "php artisan queue:work"}}}
	out, err := sandbox.RenderRecipe("p", "run1", rc, map[string]map[string]string{"app": {"DB_HOST": "db"}})
	require.NoError(t, err)
	text := string(out)
	assert.Contains(t, text, "proc-queue:")
	assert.Contains(t, text, "php artisan queue:work")
	assert.Contains(t, text, "restart: unless-stopped")
	assert.Contains(t, text, "DB_HOST: db")
}

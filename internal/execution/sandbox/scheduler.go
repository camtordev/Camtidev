package sandbox

import (
	"context"
	"log/slog"
	"time"
)

// TickInterval is how often the scheduler runs its command: the time of the container is not controlled, so
// Bunji runs the command on each tick of its own clock (D-05).
const TickInterval = time.Minute

// TickClock is the time source of the scheduler; tests inject a controllable one.
type TickClock interface {
	// After returns a channel that receives once d has elapsed.
	After(d time.Duration) <-chan time.Time
}

// SystemTickClock is the real time source of the scheduler.
type SystemTickClock struct{}

// After waits d on the real clock.
func (SystemTickClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// ExecFunc runs a command in a component of the running system and returns its output.
type ExecFunc func(ctx context.Context, component string, env map[string]string, command ...string) (string, error)

// Scheduler runs the scheduler command of the recipe in its component on every tick of the clock, like cron would
// do inside the container (HU-EJE-07).
type Scheduler struct {
	// Component and Command come from the recipe.
	Component, Command string
	// Exec runs the command in the system.
	Exec ExecFunc
	// Clock times the ticks.
	Clock TickClock
	// Logger receives the failures of a tick; nil discards them.
	Logger *slog.Logger
}

// Tick runs the command once.
func (s *Scheduler) Tick(ctx context.Context) error {
	_, err := s.Exec(ctx, s.Component, nil, "sh", "-c", s.Command)
	return err
}

// Run ticks every TickInterval until ctx ends. A failed tick is logged and the next one still runs.
func (s *Scheduler) Run(ctx context.Context) {
	logger := s.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.Clock.After(TickInterval):
			if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
				logger.WarnContext(ctx, "scheduler tick failed", "component", s.Component, "error", err)
			}
		}
	}
}

package execution

import (
	"context"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// startScheduler runs the scheduler of the recipe for as long as the system runs (HU-EJE-07, D-05). It ticks on the
// clock of Deps, so a test that controls it decides when the scheduled tasks run.
func (e *Engine) startScheduler(ctx context.Context, sys *System, rc recipe.Recipe) {
	if rc.Scheduler == nil || sys.stopScheduler != nil {
		return
	}
	clock := e.deps.TickClock
	if clock == nil {
		clock = sandbox.SystemTickClock{}
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	sys.stopScheduler = cancel
	s := &sandbox.Scheduler{Component: rc.Scheduler.Component, Command: rc.Scheduler.Command, Exec: sys.Exec,
		Clock: clock, Logger: e.deps.Logger}
	go s.Run(runCtx)
}

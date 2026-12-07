package executiontest

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Launcher is a scripted cascade.Launcher. Each Build and Up call takes the next result of its
// script; an exhausted script succeeds.
type Launcher struct {
	mu sync.Mutex
	// BuildErrors are the results of successive Build calls.
	BuildErrors []error
	// UpErrors are the results of successive Up calls.
	UpErrors []error
	// Built, Started and Stopped record the recipes of each call.
	Built, Started, Stopped []recipe.Recipe
}

var _ cascade.Launcher = (*Launcher)(nil)

// Build records rc and returns the next scripted error.
func (l *Launcher) Build(_ context.Context, _ sandbox.Target, rc recipe.Recipe) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Built = append(l.Built, rc.Clone())
	return next(&l.BuildErrors)
}

// Up records rc and returns a running system or the next scripted error.
func (l *Launcher) Up(_ context.Context, t sandbox.Target, rc recipe.Recipe) (*sandbox.Running, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Started = append(l.Started, rc.Clone())
	if err := next(&l.UpErrors); err != nil {
		return nil, err
	}
	return &sandbox.Running{Compose: sandbox.NewCompose(nil, t.Project, ""), URL: "http://127.0.0.1:1",
		Env: map[string]sandbox.Env{}}, nil
}

// Down records rc.
func (l *Launcher) Down(_ context.Context, _ sandbox.Target, rc recipe.Recipe) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Stopped = append(l.Stopped, rc.Clone())
	return nil
}

func next(script *[]error) error {
	if len(*script) == 0 {
		return nil
	}
	err := (*script)[0]
	*script = (*script)[1:]
	return err
}

// Asker answers from Answers and records every question. A missing answer is a *QuestionError.
type Asker struct {
	// Answers by question ID.
	Answers map[string]string
	// Asked records the questions in order.
	Asked []cascade.Question
}

// Ask records q and returns its answer.
func (a *Asker) Ask(_ context.Context, q cascade.Question) (string, error) {
	a.Asked = append(a.Asked, q)
	if v, ok := a.Answers[q.ID]; ok {
		return v, nil
	}
	return "", &cascade.QuestionError{Question: q}
}

// Clock is a controllable clock: Sleep advances it without waiting.
type Clock struct {
	mu  sync.Mutex
	now time.Time
	// Sleeps records every Sleep duration.
	Sleeps []time.Duration
}

// NewClock returns a Clock at t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

// Now returns the current time of the clock.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Sleep advances the clock by d.
func (c *Clock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("executiontest: sleep: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.Sleeps = append(c.Sleeps, d)
	return nil
}

// Commander records commands and answers with Respond.
type Commander struct {
	mu sync.Mutex
	// Respond returns the output and error of a command; nil means empty output and success.
	Respond func(c sandbox.Cmd) (string, error)
	// Calls records every command.
	Calls []sandbox.Cmd
}

// Run records c and calls Respond.
func (r *Commander) Run(_ context.Context, c sandbox.Cmd) (string, error) {
	r.mu.Lock()
	r.Calls = append(r.Calls, c)
	respond := r.Respond
	r.mu.Unlock()
	if respond == nil {
		return "", nil
	}
	return respond(c)
}

// Repairer counts its calls and returns the recipe unchanged; it stands in for the repair agent
// backed by the simulated LLM, to check that a run makes no LLM calls (CA-EJE-05.2).
type Repairer struct {
	mu sync.Mutex
	// Calls counts the Repair calls.
	Calls int
}

// Repair counts the call.
func (r *Repairer) Repair(_ context.Context, rc recipe.Recipe, _ *sandbox.Failure) (recipe.Recipe, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls++
	return rc, nil
}

// TickClock is the controllable time source of the scheduler: After waits until Advance moves the time far enough.
type TickClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []tickWaiter
}

type tickWaiter struct {
	at time.Time
	ch chan time.Time
}

// NewTickClock returns a TickClock at t.
func NewTickClock(t time.Time) *TickClock { return &TickClock{now: t} }

// After returns a channel that receives once Advance has moved the clock d past now.
func (c *TickClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.waiters = append(c.waiters, tickWaiter{at: c.now.Add(d), ch: ch})
	return ch
}

// Pending returns how many After calls wait for the clock.
func (c *TickClock) Pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.waiters)
}

// Advance moves the clock d forward and fires the waiters whose time has come.
func (c *TickClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	rest := c.waiters[:0]
	for _, w := range c.waiters {
		if w.at.After(c.now) {
			rest = append(rest, w)
			continue
		}
		w.ch <- c.now
	}
	c.waiters = rest
}

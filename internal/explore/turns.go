package explore

import (
	"context"
	"time"
)

// turns shares the time between the clicks and the forms while both wait, one after the other by the time that each has
// taken. When all the clicks went first, a large application reached its limits before its first form: planvio and
// fixflow-app ended with none of their forms sent, and the rules of an application are in its forms.
type turns struct {
	clicks, forms time.Duration
}

// headStart is the time that the clicks have before the forms ask for theirs: a small application needs no more, and
// its forms go after all its clicks, which open some of them.
const headStart = 2 * time.Minute

// clicksFirst reports whether the next turn is of the clicks.
func (t turns) clicksFirst() bool { return t.clicks <= t.forms+headStart }

// timed runs next and adds what it takes to spent.
func (r *run) timed(spent *time.Duration, next func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		start := r.c.deps.Clock.Now()
		err := next(ctx)
		*spent += r.c.deps.Clock.Now().Sub(start)
		return err
	}
}

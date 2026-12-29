package explore

import (
	"context"
	"slices"
	"time"
)

// The limit of states is for the whole system, and a page never seen says more than one more state of a page already
// seen. Clicks and forms made up to ten states of each page of the panel of django-locallibrary, and the limit came
// before the pages that ask whether to delete an author, a book or a genre.

// maxStates is the limit that the developer set or, without one, DefaultMaxStates for the menus, dialogs and forms and
// one state for each declared route as each role: the pages alone of a system with 70 pages and four roles spent a
// fixed limit before the first form (internara).
func maxStates(in Input, roles int) int {
	if in.Limits.MaxStates > 0 {
		return in.Limits.MaxStates
	}
	return DefaultMaxStates + roles*(len(in.Routes)+len(in.Patterns))
}

// crowded reports whether what is left of the limit is needed for the pages that wait, some of them declared routes
// with a parameter that have not had their turn (visitPatterns): the clicks and the forms go on after them.
func (r *run) crowded() bool {
	declared := r.declaredWait()
	return declared > 0 && r.short(declared+r.openersWait())
}

// pagesWait reports whether what is left of the limit is needed for the pages that wait, some of them behind a
// destructive action.
func (r *run) pagesWait() bool {
	openers := r.openersWait()
	return openers > 0 && r.short(openers+r.declaredWait())
}

// declaredWait counts the declared routes with a parameter that have not been tried.
func (r *run) declaredWait() int {
	if r.tried {
		return 0
	}
	waiting := 0
	for _, declared := range r.in.Patterns {
		if route := r.data.pattern(declared); r.triable(route) || r.asks(route) {
			waiting++
		}
	}
	return waiting
}

// openersWait counts the pages, seen by nobody, that only a destructive action opens.
func (r *run) openersWait() int {
	routes := map[string]bool{}
	for _, d := range r.destructive[r.destructDone:] {
		if route := r.opensUnseen(d); route != "" && !r.destructSeen[d.rowKey()] {
			routes[route] = true
		}
	}
	return len(routes)
}

// short reports whether a limit, the states or the time, has no room for more than the pages that wait. They never keep
// more than half of it.
func (r *run) short(waiting int) bool {
	return r.report.Stopped == "" &&
		(len(r.rec.states) >= r.maxStates-min(waiting, r.maxStates/2) || r.late(waiting))
}

// late reports whether the time left is what the pages that wait need, at the pace that this application has shown: one
// that answers slowly, or that limits the requests, needs its time kept earlier. Each page is opened as every role.
func (r *run) late(waiting int) bool {
	now := r.c.deps.Clock.Now()
	spent, left := now.Sub(r.began), r.deadline.Sub(now)
	if r.report.Visits == 0 {
		return false
	}
	need := spent / time.Duration(r.report.Visits) * time.Duration(waiting*len(r.roles))
	return left <= min(need, (spent+left)/2)
}

// makesRoom leaves the clicks of a page for after the pages that wait, when the limit has no room for both.
func (r *run) makesRoom(rest clicksLeft) bool {
	if !r.waits(rest.role) || !r.crowded() && !r.pagesWait() {
		return false
	}
	delete(r.expanded, rest.role+"\x1f"+rest.state)
	r.left = append([]clicksLeft{rest}, r.left...)
	return true
}

// opensUnseen returns the route of the page that a destructive link opens, such as the one that asks for confirmation,
// when nobody has seen it, or "".
func (r *run) opensUnseen(d destructive) string {
	t, ok := r.rec.deletingLink(d.element)
	if !ok || r.rec.screens[t.pattern] != nil {
		return ""
	}
	return t.pattern
}

// runOpeners runs, before the other destructive actions, the ones that open a page that nobody has seen.
func (r *run) runOpeners(ctx context.Context) error {
	waiting := slices.Clone(r.destructive[r.destructDone:])
	slices.SortStableFunc(waiting, func(a, b destructive) int {
		return r.lateness(a) - r.lateness(b)
	})
	copy(r.destructive[r.destructDone:], waiting)
	for r.destructDone < len(r.destructive) && r.opensUnseen(r.destructive[r.destructDone]) != "" {
		if err := r.nextDestructive(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) lateness(d destructive) int {
	if r.opensUnseen(d) != "" {
		return 0
	}
	return 1
}

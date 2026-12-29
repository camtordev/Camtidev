package explore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// maxBrowsers is how many browsers an exploration may use: a system whose pages end them all has another problem.
const maxBrowsers = 6

// sturdy is a browser that is replaced by another one when it dies, without losing what the exploration knows. Twenty
// minutes of a run were lost because two pages ended the browser (Django-eCommerce-Website). The new one has no
// session: the page that asks for the login again is what makes the role enter (revive).
type sturdy struct {
	launch  func(context.Context) (Session, error)
	session Session
	log     *slog.Logger
	// started counts the browsers, so that a tab knows that its own is not there any more.
	started int
}

func newSturdy(ctx context.Context, launch func(context.Context) (Session, error), log *slog.Logger) (*sturdy, error) {
	s := &sturdy{launch: launch, log: log, started: 1}
	var err error
	s.session, err = launch(ctx)
	return s, err
}

// Open implements Browser.
func (s *sturdy) Open(ctx context.Context) (Tab, error) {
	t := &sturdyTab{browser: s}
	if err := t.renew(ctx, s.started); err != nil {
		return nil, err
	}
	return t, nil
}

// replace starts another browser, unless somebody did it since the one that a tab had.
func (s *sturdy) replace(ctx context.Context, dead int, cause error) error {
	if s.started > dead {
		return nil
	}
	if s.started >= maxBrowsers || ctx.Err() != nil {
		return cause
	}
	s.log.WarnContext(ctx, "the browser ended, going on with another one", "error", cause)
	_ = s.session.Close(ctx) // it is dead: there may be nothing to close
	next, err := s.launch(ctx)
	if err != nil {
		return errors.Join(cause, err)
	}
	s.session = next
	s.started++
	return nil
}

// sturdyTab is a tab that goes on in the browser that replaces its own.
type sturdyTab struct {
	browser *sturdy
	tab     Tab
	// of is the number of the browser that has the tab.
	of int
}

// renew opens the tab in the current browser, or in another one when that one does not open it.
func (t *sturdyTab) renew(ctx context.Context, dead int) error {
	for {
		tab, err := t.browser.session.Open(ctx)
		if err == nil {
			t.tab, t.of = tab, t.browser.started
			return nil
		}
		if err := t.browser.replace(ctx, dead, err); err != nil {
			return err
		}
		dead = t.browser.started
	}
}

// died reports whether an error is of a browser that is not there: a page that does not answer in time is not one.
func died(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && !errors.Is(err, context.DeadlineExceeded)
}

// back opens the tab again after its browser died.
func (t *sturdyTab) back(ctx context.Context, cause error) error {
	if err := t.browser.replace(ctx, t.of, cause); err != nil {
		return err
	}
	return t.renew(ctx, t.browser.started)
}

// Visit implements Tab. The address is tried once more in the new browser, since the one that ended the other may have
// been the page before; one that ends both does not answer.
func (t *sturdyTab) Visit(ctx context.Context, url string) (Page, error) {
	page, err := t.tab.Visit(ctx, url)
	for try := 0; try < 2 && died(ctx, err); try++ {
		if err := t.back(ctx, err); err != nil {
			return page, err
		}
		if try > 0 {
			return page, fmt.Errorf("%w: %s ended the browser twice", context.DeadlineExceeded, url)
		}
		page, err = t.tab.Visit(ctx, url)
	}
	return page, err
}

// act does something in the page of the tab. When the browser dies there is no page to do it again in: the tab is ready
// for the next one, and the error is of this action.
func (t *sturdyTab) act(ctx context.Context, do func() (Page, error)) (Page, error) {
	page, err := do()
	if errors.Is(err, context.Canceled) && died(ctx, err) {
		if back := t.back(ctx, err); back != nil {
			return page, back
		}
	}
	return page, err
}

// Submit implements Tab.
func (t *sturdyTab) Submit(ctx context.Context, fills []Fill, submit string) (Page, error) {
	return t.act(ctx, func() (Page, error) { return t.tab.Submit(ctx, fills, submit) })
}

// Probe implements Tab.
func (t *sturdyTab) Probe(ctx context.Context, fills []Fill, submit string) (Page, error) {
	return t.act(ctx, func() (Page, error) { return t.tab.Probe(ctx, fills, submit) })
}

// Click implements Tab.
func (t *sturdyTab) Click(ctx context.Context, selector string) (Page, error) {
	return t.act(ctx, func() (Page, error) { return t.tab.Click(ctx, selector) })
}

// Look implements looker when the tab of the browser does.
func (t *sturdyTab) Look(ctx context.Context) (Page, error) {
	l, ok := t.tab.(looker)
	if !ok {
		return Page{}, errNoLook
	}
	return t.act(ctx, func() (Page, error) { return l.Look(ctx) })
}

// Confirm implements Tab.
func (t *sturdyTab) Confirm(ctx context.Context, selector string) (Page, error) {
	return t.act(ctx, func() (Page, error) { return t.tab.Confirm(ctx, selector) })
}

// Close implements Tab.
func (t *sturdyTab) Close(ctx context.Context) error {
	if t.of != t.browser.started {
		return nil // it went with its browser
	}
	return t.tab.Close(ctx)
}

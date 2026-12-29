package explore

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// errLimited reports an action that the application did not attend, because there had been too many requests.
var errLimited = errors.New("explore: the application limits the requests")

// maxLimitWaits is how many pauses of limitPause an answer of "too many requests" is waited for: the usual window is a
// minute.
const maxLimitWaits = 6

// patient is a browser that respects the limit of requests of the application. "Too many requests" (HTTP 429) is an
// answer about the client and not a page: taken as one, 67 of the 71 states of mini-digi were the same message, and
// every route seemed open to its role. It waits until the application answers again, and learns from it how many
// requests fit in a window: a page can be asked for again, but a form that was refused half way cannot, so the pause
// has to come before.
//
// The tabs share it, since the application sees one client.
type patient struct {
	browser Browser
	clock   Clock
	pause   func(context.Context, time.Duration) error
	log     *slog.Logger

	// used counts the requests since the window began, and began is when; both are only known after a first wait.
	used  int
	began time.Time
	// room is how many requests fit in a window, and window how long one lasts; zero while unknown.
	room   int
	window time.Duration
	// last is how many requests the last action needed: what the next one may need.
	last int
	// hopeless says that the application did not answer after every pause: it is not waited for again until it does.
	hopeless bool
}

func newPatient(deps Deps) Browser {
	if deps.Browser == nil {
		return nil
	}
	return &patient{browser: deps.Browser, clock: deps.Clock, pause: deps.Pause, log: deps.Logger}
}

// Open implements Browser.
func (p *patient) Open(ctx context.Context) (Tab, error) {
	tab, err := p.browser.Open(ctx)
	if err != nil {
		return nil, err
	}
	t := &patientTab{limits: p, tab: tab}
	if l, ok := tab.(looker); ok {
		return patientLooker{patientTab: t, looker: l}, nil
	}
	return t, nil
}

// limited reports whether the application did not attend the request of a page.
func (p Page) limited() bool { return p.Status == http.StatusTooManyRequests }

// attended counts the requests of a page that the application had to attend, and says whether one was refused.
func (p Page) attended() (n int, refused bool) {
	for _, q := range p.Requests {
		if (q.Type == "Document" || q.Type == "XHR" || q.Type == "Fetch") && !isExternal(q.URL) {
			n++
			refused = refused || q.Status == http.StatusTooManyRequests
		}
	}
	return max(n, 1), refused || p.limited()
}

// before waits for the next window when the action that comes may not fit in this one.
func (p *patient) before(ctx context.Context) error {
	if p.room == 0 || p.window == 0 || p.used+p.last < p.room {
		return nil
	}
	if left := p.window - p.clock.Now().Sub(p.began); left > 0 {
		if err := p.pause(ctx, left); err != nil {
			return err
		}
	}
	p.used, p.began = 0, p.clock.Now()
	return nil
}

// note learns from the answer to an action.
func (p *patient) note(page Page) {
	n, refused := page.attended()
	if refused && !p.began.IsZero() && p.used > 0 {
		if room := p.used + n - 1; p.room == 0 || room < p.room {
			p.room = max(room, 1)
		}
	}
	p.used += n
	p.last = n
	if !page.limited() {
		p.hopeless = false
	}
}

// renewed starts to count a window: the application answers again after a wait.
func (p *patient) renewed(ctx context.Context, page Page) {
	now := p.clock.Now()
	if !p.began.IsZero() {
		if window := now.Sub(p.began); p.window == 0 || window < p.window {
			p.window = window
		}
	}
	n, _ := page.attended()
	p.used, p.began, p.last, p.hopeless = n, now, n, false
	p.log.InfoContext(ctx, "the application limits the requests", "fit", p.room, "window", p.window.String())
}

// patientTab is a tab of a patient browser.
type patientTab struct {
	limits *patient
	tab    Tab
}

// Visit implements Tab. The address is asked for again until the application attends it; the page is the refusal only
// when it never does.
func (t *patientTab) Visit(ctx context.Context, url string) (Page, error) {
	p := t.limits
	if err := p.before(ctx); err != nil {
		return Page{}, err
	}
	page, err := t.tab.Visit(ctx, url)
	if err != nil {
		return page, err
	}
	p.note(page)
	for try := 0; page.limited() && !p.hopeless; try++ {
		if try == maxLimitWaits {
			p.hopeless = true
			p.log.WarnContext(ctx, "the application goes on refusing the requests: its pages are not seen", "url", url)
			break
		}
		if err := p.pause(ctx, limitPause); err != nil {
			return page, err
		}
		if page, err = t.tab.Visit(ctx, url); err != nil {
			return page, err
		}
		if !page.limited() {
			p.renewed(ctx, page)
		}
	}
	return page, nil
}

// act does something in the page of the tab, when it fits in the window.
func (t *patientTab) act(ctx context.Context, do func() (Page, error)) (Page, error) {
	if err := t.limits.before(ctx); err != nil {
		return Page{}, err
	}
	page, err := do()
	if err == nil {
		t.limits.note(page)
	}
	return page, err
}

// attend is act for what may be left undone: a refusal is not a page that the action opened.
func (t *patientTab) attend(ctx context.Context, do func() (Page, error)) (Page, error) {
	page, err := t.act(ctx, do)
	if err == nil && page.limited() {
		return page, errLimited
	}
	return page, err
}

// Submit implements Tab. Who sends a login decides what to do when it is refused.
func (t *patientTab) Submit(ctx context.Context, fills []Fill, submit string) (Page, error) {
	return t.act(ctx, func() (Page, error) { return t.tab.Submit(ctx, fills, submit) })
}

// Probe implements Tab.
func (t *patientTab) Probe(ctx context.Context, fills []Fill, submit string) (Page, error) {
	return t.attend(ctx, func() (Page, error) { return t.tab.Probe(ctx, fills, submit) })
}

// Click implements Tab.
func (t *patientTab) Click(ctx context.Context, selector string) (Page, error) {
	return t.attend(ctx, func() (Page, error) { return t.tab.Click(ctx, selector) })
}

// Confirm implements Tab.
func (t *patientTab) Confirm(ctx context.Context, selector string) (Page, error) {
	return t.attend(ctx, func() (Page, error) { return t.tab.Confirm(ctx, selector) })
}

// Close implements Tab.
func (t *patientTab) Close(ctx context.Context) error { return t.tab.Close(ctx) }

// patientLooker is a patientTab whose page can be read again.
type patientLooker struct {
	*patientTab
	looker
}

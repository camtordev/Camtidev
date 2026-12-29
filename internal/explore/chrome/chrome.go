package chrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// Defaults of Options.
const (
	// DefaultPageTimeout bounds the load of one page.
	DefaultPageTimeout = 20 * time.Second
	// DefaultQuiet is how long the network must stay idle after a load or a click.
	DefaultQuiet = 300 * time.Millisecond
	// DefaultSettle bounds the wait for the network to become idle.
	DefaultSettle = 5 * time.Second
	// clickTimeout bounds the wait for an element to click: one that is not visible by then is
	// skipped rather than waited for until the page timeout.
	clickTimeout = 3 * time.Second
	// recoverTimeout bounds each order that brings a stuck page back.
	recoverTimeout = 5 * time.Second
)

// Viewport of every tab, in CSS pixels.
const (
	viewportWidth  = 1280
	viewportHeight = 800
)

// Options configure a Browser; zero values take the defaults.
type Options struct {
	PageTimeout time.Duration
	Quiet       time.Duration
	Settle      time.Duration
}

func (o Options) withDefaults() Options {
	if o.PageTimeout <= 0 {
		o.PageTimeout = DefaultPageTimeout
	}
	if o.Quiet <= 0 {
		o.Quiet = DefaultQuiet
	}
	if o.Settle <= 0 {
		o.Settle = DefaultSettle
	}
	return o
}

// Browser is the explore.Browser over one Chromium.
type Browser struct {
	ctx    context.Context
	cancel context.CancelFunc
	opts   Options
	mu     sync.Mutex
	spent  spent
	shown  shown
	noise  noise
}

var _ explore.Browser = (*Browser)(nil)

// NewBrowser starts the browser of the allocator context allocCtx (see the launchers).
func NewBrowser(allocCtx context.Context, opts Options) (*Browser, error) {
	ctx, cancel := chromedp.NewContext(allocCtx)
	if err := chromedp.Do(ctx); err != nil {
		cancel()
		return nil, fmt.Errorf("%w: start: %w", explore.ErrBrowser, err)
	}
	return &Browser{ctx: ctx, cancel: cancel, opts: opts.withDefaults()}, nil
}

// Close closes the browser.
func (b *Browser) Close() {
	b.cancel()
}

// Open returns a tab in a new browser context, so each role has its own cookies. ctx only bounds
// the opening; the tab lives until Close.
func (b *Browser) Open(ctx context.Context) (explore.Tab, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	tctx, cancel := chromedp.NewContext(b.ctx, chromedp.WithNewBrowserContext())
	t := &tab{ctx: tctx, cancel: cancel, opts: b.opts, log: &eventLog{noise: &b.noise}, spent: &b.spent,
		shown: &b.shown}
	if err := chromedp.Do(tctx, chromedp.EmulateViewport(viewportWidth, viewportHeight)); err != nil {
		cancel()
		return nil, fmt.Errorf("%w: open tab: %w", explore.ErrBrowser, err)
	}
	if err := ctx.Err(); err != nil {
		cancel()
		return nil, fmt.Errorf("chrome: open tab: %w", err)
	}
	size := int64(maxBody)
	if _, err := chromedp.Call(tctx, network.Enable, network.EnableParams{MaxPostDataSize: &size}); err != nil {
		cancel()
		return nil, fmt.Errorf("%w: read what the requests send: %w", explore.ErrBrowser, err)
	}
	t.log.listen(tctx)
	return t, nil
}

// tab is one explore.Tab.
type tab struct {
	ctx    context.Context
	cancel context.CancelFunc
	opts   Options
	log    *eventLog
	spent  *spent
	shown  *shown
}

// Visit navigates to url and waits for the load and for the network to become idle. A load beyond
// the page timeout is stopped and reported in the page.
func (t *tab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if strings.Contains(url, "#") {
		// From the same page the browser would only change the address, without loading anything.
		bctx, stop := t.limit(ctx, t.opts.PageTimeout)
		_ = chromedp.Do(bctx, chromedp.Navigate("about:blank"))
		stop()
	}
	m := t.log.mark()
	lctx, cancel := t.limit(ctx, t.opts.PageTimeout)
	resp, err := chromedp.Run(lctx, chromedp.NavigateResponse(url))
	cancel()
	p := explore.Page{}
	switch {
	case errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil:
		p.TimedOut = true
		sctx, stop := t.limit(ctx, recoverTimeout)
		_, _ = chromedp.Call(sctx, page.StopLoading, struct{}{})
		stop()
	case err != nil && !isLoadError(err):
		return explore.Page{}, fmt.Errorf("chrome: navigate %s: %w", url, err)
	case resp != nil:
		p.Status = int(resp.Status)
	}
	return t.finish(ctx, m, p)
}

// Submit types each value into its field, clicks the submit element and waits for the page.
func (t *tab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	m := t.log.mark()
	lctx, cancel := t.limit(ctx, t.opts.PageTimeout)
	defer cancel()
	for _, f := range fills {
		if err := fill(lctx, f); err != nil {
			return explore.Page{}, err
		}
	}
	if err := chromedp.Do(lctx, chromedp.Click(chromedp.CSS(submit))); err != nil {
		return explore.Page{}, fmt.Errorf("chrome: click %s: %w", submit, err)
	}
	return t.finish(ctx, m, explore.Page{})
}

// Probe writes the values with a script, turns off the browser validation of the form and clicks
// the submit element, so the server validation answers (HU-EXP-03).
func (t *tab) Probe(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	m := t.log.mark()
	lctx, cancel := t.limit(ctx, t.opts.PageTimeout)
	defer cancel()
	type fill struct {
		Selector string `json:"selector"`
		Value    string `json:"value"`
	}
	list := make([]fill, 0, len(fills))
	for _, f := range fills {
		list = append(list, fill(f))
	}
	args, err := json.Marshal(list)
	if err != nil {
		return explore.Page{}, fmt.Errorf("chrome: encode fills: %w", err)
	}
	sel, err := json.Marshal(submit)
	if err != nil {
		return explore.Page{}, fmt.Errorf("chrome: encode submit: %w", err)
	}
	found, err := chromedp.Run(lctx, chromedp.Evaluate[bool](fmt.Sprintf(probeScript, args, sel)))
	if err != nil {
		return explore.Page{}, fmt.Errorf("chrome: probe fill: %w", err)
	}
	if !found {
		return explore.Page{}, fmt.Errorf("chrome: probe: no submit element %s", submit)
	}
	if err := chromedp.Do(lctx, chromedp.Click(chromedp.CSS(submit))); err != nil {
		return explore.Page{}, fmt.Errorf("chrome: click %s: %w", submit, err)
	}
	return t.finish(ctx, m, explore.Page{})
}

// Click clicks the element found by selector and waits for the page (HU-EXP-02).
func (t *tab) Click(ctx context.Context, selector string) (explore.Page, error) {
	m := t.log.mark()
	cctx, cancel := t.limit(ctx, clickTimeout)
	err := chromedp.Do(cctx, chromedp.Click(chromedp.CSS(selector)))
	cancel()
	if err != nil {
		return explore.Page{}, fmt.Errorf("chrome: click %s: %w", selector, err)
	}
	return t.finish(ctx, m, explore.Page{})
}

// Look reads the page as it is now, after its network settles.
func (t *tab) Look(ctx context.Context) (explore.Page, error) {
	return t.finish(ctx, t.log.mark(), explore.Page{})
}

// Confirm clicks selector and accepts the JavaScript dialogs it opens, such as a confirm() before a
// delete (HU-EXP-04). The dialogs of every other action are dismissed.
func (t *tab) Confirm(ctx context.Context, selector string) (explore.Page, error) {
	t.log.accept.Store(true)
	defer t.log.accept.Store(false)
	return t.Click(ctx, selector)
}

// finish waits for the network to settle and reads the page. A page whose scripts never end answers nothing, and
// neither would the next ones of the tab: its scripts are stopped and it is read once more. When they start again, its
// process is ended, and the next page gets another one with the same session.
func (t *tab) finish(ctx context.Context, m mark, p explore.Page) (explore.Page, error) {
	loaded := time.Now()
	quiet := t.settle(ctx, m)
	settled := time.Now()
	t.readRefusals(ctx, m)
	out, err := t.readStill(ctx, m, p)
	t.spent.add(loaded.Sub(m.at), settled.Sub(loaded), time.Since(settled), quiet)
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return out, err
	}
	sctx, cancel := t.limit(ctx, recoverTimeout)
	_, _ = chromedp.Call(sctx, runtime.TerminateExecution, struct{}{})
	cancel()
	p.TimedOut = true
	if out, err = t.readStill(ctx, m, p); !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return out, err
	}
	kctx, stop := t.limit(ctx, recoverTimeout)
	defer stop()
	_, _ = chromedp.Call(kctx, page.Crash, struct{}{})
	return out, err
}

// read reads the page as it is now.
func (t *tab) read(ctx context.Context, m mark, p explore.Page) (explore.Page, error) {
	sctx, cancel := t.limit(ctx, t.opts.PageTimeout)
	defer cancel()
	url, err := chromedp.Run(sctx, chromedp.Location())
	if err != nil {
		return explore.Page{}, fmt.Errorf("chrome: location: %w", err)
	}
	p.URL = url
	p.Requests, p.Exceptions = t.log.since(m)
	p.Confirmed = t.log.dialogsSince(m)
	if p.Status == 0 {
		p.Status = lastDocumentStatus(p.Requests)
	}
	if p.Status == 0 {
		p.Status = t.log.lastCallStatus(m)
	}
	if err := snapshotStill(sctx, &p); err != nil {
		return explore.Page{}, err
	}
	if t.shown.again(p) {
		p.Capture = func() []byte {
			png, err := t.capture(ctx, m)
			if err != nil {
				return nil
			}
			return png
		}
		return p, nil
	}
	if p.Screenshot, err = t.capture(ctx, m); err != nil {
		return explore.Page{}, err
	}
	return p, nil
}

// settle waits until no request is in flight and the network stayed idle for the quiet period,
// up to the settle limit, and reports whether it did.
func (t *tab) settle(ctx context.Context, m mark) bool {
	quiet := t.wait(ctx, m)
	if ctx.Err() == nil {
		t.log.settled(m, quiet, t.opts.Quiet)
	}
	return quiet
}

func (t *tab) wait(ctx context.Context, m mark) bool {
	start := time.Now()
	deadline := start.Add(t.opts.Settle)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for !t.log.quiet(m, start, t.opts.Quiet) {
		if !time.Now().Before(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-t.ctx.Done():
			return false
		case <-tick.C:
		}
	}
	return true
}

// limit derives from the tab a context bounded by d that also ends with ctx.
func (t *tab) limit(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	lctx, cancel := context.WithTimeout(t.ctx, d)
	stop := context.AfterFunc(ctx, cancel)
	return lctx, func() {
		stop()
		cancel()
	}
}

// Close closes the tab and disposes its browser context.
func (t *tab) Close(context.Context) error {
	t.cancel()
	t.log.wg.Wait()
	return nil
}

func lastDocumentStatus(reqs []explore.Request) int {
	status := 0
	for _, r := range reqs {
		if r.Type == "Document" {
			status = r.Status
		}
	}
	return status
}

func isLoadError(err error) bool {
	var le *chromedp.LoadError
	return errors.As(err, &le)
}

// fill types a value into a field as a user does, on a field emptied first. chromedp.Clear does not empty a field a
// framework fills (pingcrm prefills its demo user): the typed value was appended, the email became invalid and the
// browser blocked the login without a word. The field is emptied through its native setter, typed into, and set
// once more when the framework kept something else.
func fill(ctx context.Context, f explore.Fill) error {
	sel, err := json.Marshal(f.Selector)
	if err != nil {
		return fmt.Errorf("chrome: encode selector: %w", err)
	}
	value, err := json.Marshal(f.Value)
	if err != nil {
		return fmt.Errorf("chrome: encode value: %w", err)
	}
	chosen, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(chooseScript, sel, value)))
	if err != nil || chosen {
		return err
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(setValueScript, sel, `""`))); err != nil {
		return fmt.Errorf("chrome: empty %s: %w", f.Selector, err)
	}
	if err := chromedp.Do(ctx, chromedp.SendKeys(chromedp.CSS(f.Selector), f.Value)); err != nil {
		return fmt.Errorf("chrome: fill %s: %w", f.Selector, err)
	}
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(valueIsScript, sel, value)))
	if err != nil || ok {
		return err
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](fmt.Sprintf(setValueScript, sel, value))); err != nil {
		return fmt.Errorf("chrome: set %s: %w", f.Selector, err)
	}
	return nil
}

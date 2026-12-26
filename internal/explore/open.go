package explore

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// How long a page is tried again while the component behind the gateway restarts.
const (
	restartPause = time.Second
	restartTries = 15
)

// maxHung is how many pages in a row may not answer before the browser is taken for broken.
const maxHung = 3

// pause waits d or until ctx ends.
func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// open loads url. An application that an earlier probe brought down restarts by itself (HU-EJE-06), and until then
// the gateway answers 502: without the wait, one bad form left the rest of the exploration in errors (Mybrary). A
// page that keeps failing is returned as it is, and the next one does not wait again until something answers.
//
// A page whose scripts never end does not answer at all. It is returned as one that timed out: it must not cost what
// the rest of the exploration found (inventory-management-system), and it is not opened again: a page that keeps its
// state in the browser blocks every time. Several in a row mean that it is the browser.
func (r *run) open(ctx context.Context, tab Tab, url string) (Page, error) {
	if r.stuck[url] {
		return Page{URL: url, TimedOut: true}, nil
	}
	page, err := r.load(ctx, tab, url)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil && r.hung < maxHung {
		r.hung++
		r.stuck[url] = true
		r.c.deps.Logger.WarnContext(ctx, "the page does not answer", "url", url, "error", err)
		return Page{URL: url, TimedOut: true}, nil
	}
	for try := 0; err == nil && page.Status == http.StatusBadGateway && !r.down && try < restartTries; try++ {
		if err := r.c.deps.Pause(ctx, restartPause); err != nil {
			return page, err
		}
		page, err = tab.Visit(ctx, url)
	}
	if err == nil {
		r.hung = 0
		r.down = page.Status == http.StatusBadGateway
	}
	return page, err
}

// maxSlashTries is how many addresses that do not exist are tried again with a slash at the end, while none has shown
// that the application needs it.
const maxSlashTries = 6

// load visits an address. The addresses are kept without the slash at their end, and most applications take both
// forms or send from one to the other; one that does neither answers 404 to every page (Vesture, with APPEND_SLASH
// turned off).
func (r *run) load(ctx context.Context, tab Tab, address string) (Page, error) {
	page, err := tab.Visit(ctx, address)
	if err != nil || page.Status != http.StatusNotFound || !r.slashed && r.slashTries >= maxSlashTries {
		return page, err
	}
	with, ok := withSlash(address)
	if !ok {
		return page, nil
	}
	r.slashTries++
	again, err := tab.Visit(ctx, with)
	if err != nil || again.Status == http.StatusNotFound {
		return page, err
	}
	r.slashed = true
	return again, nil
}

// withSlash returns an address with a slash at the end of its path, and false when it has one or names a file.
func withSlash(address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Fragment != "" || strings.HasSuffix(u.Path, "/") || path.Ext(u.Path) != "" {
		return "", false
	}
	u.Path += "/"
	return u.String(), true
}

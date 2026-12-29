package explore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// looker is a Tab that can read its page again without doing anything in it.
type looker interface {
	Look(ctx context.Context) (Page, error)
}

// errNoLook reports a tab that cannot read its page again.
var errNoLook = errors.New("explore: the page cannot be read again")

const (
	// lookPause is how long a page has to change by itself before it is read again.
	lookPause = 3 * time.Second
	// maxLooks is how many times a page that works by itself, as the last step of an installer, is read again.
	maxLooks = 10
)

// lookAgain reads the page of tab after a pause, and reports whether it could.
func (r *run) lookAgain(ctx context.Context, tab Tab) (Page, bool, error) {
	l, ok := tab.(looker)
	if !ok {
		return Page{}, false, nil
	}
	if err := r.c.deps.Pause(ctx, lookPause); err != nil {
		return Page{}, false, err
	}
	page, err := l.Look(ctx)
	if errors.Is(err, errNoLook) {
		return Page{}, false, nil
	}
	if err != nil {
		return Page{}, false, fmt.Errorf("%w: read the page again: %w", ErrBrowser, err)
	}
	return page, true, nil
}

// accepted reports whether a script of the page sent something that the server accepted: an application of a single
// page shows it a moment later, by a message or by going to another page.
func (p Page) accepted() bool {
	return slices.ContainsFunc(p.Requests, func(q Request) bool {
		byScript := q.Type == "XHR" || q.Type == "Fetch"
		return byScript && q.Method != http.MethodGet && !isExternal(q.URL) && q.Status >= 200 && q.Status < 300
	})
}

// lateLanding returns where a login leads when the server accepted what the page sent and the page had not left the
// login yet; otherwise it returns landing.
func (r *run) lateLanding(ctx context.Context, tab Tab, landing Page) (Page, error) {
	if !landing.hasPassword() || landing.Status >= http.StatusBadRequest || !landing.accepted() {
		return landing, nil
	}
	later, ok, err := r.lookAgain(ctx, tab)
	if err != nil || !ok || later.hasPassword() {
		return landing, err
	}
	later.Requests = append(landing.Requests, later.Requests...)
	if later.Status == 0 {
		later.Status = landing.Status
	}
	return later, nil
}

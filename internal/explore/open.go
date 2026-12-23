package explore

import (
	"context"
	"net/http"
	"time"
)

// How long a page is tried again while the component behind the gateway restarts.
const (
	restartPause = time.Second
	restartTries = 15
)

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
func (r *run) open(ctx context.Context, tab Tab, url string) (Page, error) {
	page, err := tab.Visit(ctx, url)
	for try := 0; err == nil && page.Status == http.StatusBadGateway && !r.down && try < restartTries; try++ {
		if err := r.c.deps.Pause(ctx, restartPause); err != nil {
			return page, err
		}
		page, err = tab.Visit(ctx, url)
	}
	if err == nil {
		r.down = page.Status == http.StatusBadGateway
	}
	return page, err
}

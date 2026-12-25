package chrome

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// maxReads is how many times a page that goes on to another one by itself is read.
const maxReads = 3

// goneMessages are what Chrome says when the document that was being read is not there any more.
var goneMessages = []string{"Cannot find context with specified id", "Execution context was destroyed",
	"Inspected target navigated or closed", "Cannot find default execution context", "uniqueContextId not found"}

// errMoved is returned when the document at the end of a reading is not the one of its start: without an error of
// Chrome, the page was kept without its elements.
var errMoved = errors.New("chrome: the page went on to another one while it was read")

// documentScript identifies the document of the page.
const documentScript = `String(performance.timeOrigin)`

// snapshotStill is snapshot for a document that is still there when it ends.
func snapshotStill(ctx context.Context, p *explore.Page) error {
	before, err := chromedp.Run(ctx, chromedp.Evaluate[string](documentScript))
	if err != nil {
		return fmt.Errorf("chrome: document: %w", err)
	}
	if err := snapshot(ctx, p); err != nil {
		return err
	}
	after, err := chromedp.Run(ctx, chromedp.Evaluate[string](documentScript))
	if err != nil {
		return fmt.Errorf("chrome: document: %w", err)
	}
	if after != before {
		return errMoved
	}
	return nil
}

// movedOn reports whether a page was replaced by another one while it was read, as one that shows a message and goes
// back to the list a moment later. It was taken for the end of the browser (mini-digi).
func movedOn(err error) bool {
	if err == nil || errors.Is(err, errMoved) {
		return err != nil
	}
	for _, m := range goneMessages {
		if strings.Contains(err.Error(), m) {
			return true
		}
	}
	return false
}

// readStill reads the page and, when it goes on to another one meanwhile, waits for that one and reads it.
func (t *tab) readStill(ctx context.Context, m mark, p explore.Page) (explore.Page, error) {
	out, err := t.read(ctx, m, p)
	for try := 1; try < maxReads && movedOn(err) && ctx.Err() == nil; try++ {
		t.settle(ctx, m)
		out, err = t.read(ctx, m, p)
	}
	return out, err
}

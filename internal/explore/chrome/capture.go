package chrome

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sync"

	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// shown are the pages that a browser has already shown. An exploration opens the same page many times, to click each of
// its controls and to send its forms, and only the first picture of it is kept.
type shown struct {
	mu   sync.Mutex
	seen map[string]bool
}

var numbers = regexp.MustCompile(`\d+`)

// again reports whether a page with this address, of any record, and this structure was shown before.
func (s *shown) again(p explore.Page) bool {
	key := numbers.ReplaceAllString(p.URL, "") + "\x1f" + p.Fingerprint
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	was := s.seen[key]
	s.seen[key] = true
	return was
}

// capture takes a picture of the tab, that must still show what the action of m left.
func (t *tab) capture(ctx context.Context, m mark) ([]byte, error) {
	if !t.log.latest(m) {
		return nil, errors.New("chrome: screenshot: the tab shows another page")
	}
	sctx, cancel := t.limit(ctx, t.opts.PageTimeout)
	defer cancel()
	png, err := chromedp.Run(sctx, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, fmt.Errorf("chrome: screenshot: %w", err)
	}
	return png, nil
}

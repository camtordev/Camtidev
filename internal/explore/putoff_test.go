package explore_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// clickSite counts the buttons that are clicked.
type clickSite struct {
	*exploretest.Site
	clicks int
}

func (s *clickSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return clickTab{Tab: tab, site: s}, err
}

type clickTab struct {
	explore.Tab
	site *clickSite
}

func (t clickTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	t.site.clicks++
	return t.Tab.Click(ctx, selector)
}

// CA-EXP-07.1, HU-EXP-02: the buttons of the pages are clicked once every known page has been seen: wherever a run is
// cut among its clicks, no page is left without a visit (invento).
func TestEXP07_1_PagesBeforeTheirButtons(t *testing.T) {
	in, cut := demoInput(), 0
	for seconds := 1; seconds <= 90; seconds++ {
		in.Limits.Timeout = time.Duration(seconds) * time.Second
		clock := &stepClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Second}
		site := &clickSite{Site: exploretest.DemoSite()}
		res, err := explore.New(explore.Deps{Browser: site, Clock: clock}).Explore(context.Background(), in)
		require.NoError(t, err)
		if site.clicks == 0 || len(res.Report.Frontier) == 0 {
			continue // it was cut before or after its clicks
		}
		cut++
		assert.Empty(t, res.Report.PendingVisits, seconds)
	}
	assert.Positive(t, cut, "some run is cut among its clicks")
}

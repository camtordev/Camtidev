package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// leavingSite has a button without a name, as an icon, that ends the session of the tab.
type leavingSite struct{ *exploretest.Site }

func (s leavingSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &leavingTab{Tab: tab, site: s.Site}, err
}

type leavingTab struct {
	explore.Tab
	site *exploretest.Site
	gone bool
}

func (t *leavingTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.gone {
		url = t.site.Base + t.site.LoginPath
	}
	return t.Tab.Visit(ctx, url)
}

func (t *leavingTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	t.gone = false
	return t.Tab.Submit(ctx, fills, submit)
}

func (t *leavingTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	if selector != "#leave" {
		return t.Tab.Click(ctx, selector)
	}
	page, err := t.Tab.Click(ctx, selector)
	t.gone = true
	page.Requests = append(page.Requests, explore.Request{Method: "POST", URL: t.site.Base + "/logout", Status: 302})
	return page, err
}

// CA-EXP-01.2: a button that ends the session without saying so does not turn the rest of the pages into denied ones.
func TestEXP01_2_SessionEndedByAnIcon(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages["/panel"]
	panel.Page.Elements = append([]explore.Element{{Role: "button", Tag: "button", Type: "button", Selector: "#leave"}},
		panel.Page.Elements...)
	site.Pages["/panel"] = panel

	res, err := explore.New(explore.Deps{Browser: leavingSite{site}}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/clientes").Access["admin"])
	leaves := 0
	for _, c := range site.Clicks() {
		if c == "/panel #leave" {
			leaves++
		}
	}
	assert.Equal(t, 1, leaves)
}

package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// turboSite answers the login with a redirection, and its page is read before it follows it.
type turboSite struct {
	*exploretest.Site
	opens bool
}

func (s turboSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &turboTab{Tab: tab, site: s}, err
}

type turboTab struct {
	explore.Tab
	site turboSite
	last explore.Page
	in   bool
}

func (t *turboTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.in && url == t.site.Base+t.site.LoginPath {
		return explore.Page{URL: t.site.Base + "/clientes", Status: 500}, nil // the home breaks with the data
	}
	page, err := t.Tab.Visit(ctx, url)
	t.last = page
	return page, err
}

func (t *turboTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	if t.site.opens {
		if _, err := t.Tab.Submit(ctx, fills, submit); err != nil {
			return explore.Page{}, err
		}
		t.in = true
	}
	page := t.last
	page.Status = 303
	return page, nil
}

// CA-EXP-01.1: a login answered with a redirection that the page did not follow yet opened the session when its page
// sends elsewhere, even to a home that breaks (budget_app, Rails with Turbo), and was refused when it asks for the
// password again.
func TestEXP01_1_LoginReadBeforeItsRedirection(t *testing.T) {
	for _, opens := range []bool{true, false} {
		site := turboSite{Site: exploretest.DemoSite(), opens: opens}

		res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

		require.NoError(t, err)
		assert.Equal(t, opens, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
	}
}

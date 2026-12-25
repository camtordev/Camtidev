package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// homelessSite sends who signs in to a page that is not there; keeps says whether the session was opened.
type homelessSite struct {
	*exploretest.Site
	keeps bool
}

func (s homelessSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &homelessTab{Tab: tab, site: s}, err
}

type homelessTab struct {
	explore.Tab
	site homelessSite
	in   bool
}

func (t *homelessTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	if t.site.keeps {
		if _, err := t.Tab.Submit(ctx, fills, submit); err != nil {
			return explore.Page{}, err
		}
		t.in = true
	}
	return explore.Page{URL: t.site.Base + "/home", Status: 404}, nil
}

func (t *homelessTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.in && url == t.site.Base+t.site.LoginPath {
		return explore.Page{URL: t.site.Base + "/home", Status: 404}, nil
	}
	return t.Tab.Visit(ctx, url)
}

// CA-EXP-01.1: a login that sends to a home that is not there opened the session when the page of the login does not
// ask for the password again (valoria-parfume-ecommerce); when it does, the login was refused.
func TestEXP01_1_LoginWithoutAHome(t *testing.T) {
	for keeps, visits := range map[bool]bool{true: true, false: false} {
		site := homelessSite{Site: exploretest.DemoSite(), keeps: keeps}

		res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

		require.NoError(t, err)
		assert.Equal(t, keeps, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
		assert.Equal(t, visits, site.Visits("/clientes") > 0)
	}
}

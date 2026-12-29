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

// lateSite accepts the login by a script, and leaves the page of the login only a moment later.
type lateSite struct{ *exploretest.Site }

func (s lateSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &lateTab{Tab: tab, site: s}, err
}

type lateTab struct {
	explore.Tab
	site  lateSite
	after explore.Page
}

func (t *lateTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	login, err := t.Visit(ctx, t.site.Base+t.site.LoginPath)
	if err != nil {
		return login, err
	}
	if t.after, err = t.Tab.Submit(ctx, fills, submit); err != nil {
		return login, err
	}
	login.Requests = []explore.Request{{Method: "POST", URL: t.site.Base + "/api/sign-in", Type: "Fetch", Status: 200}}
	return login, nil
}

func (t *lateTab) Look(context.Context) (explore.Page, error) { return t.after, nil }

// CA-EXP-01.1: a page that shows the login for a moment after the server accepted it is read again before saying that
// the user was refused.
func TestEXP01_1_LoginThatLeavesLater(t *testing.T) {
	site := lateSite{exploretest.DemoSite()}
	pause := func(context.Context, time.Duration) error { return nil }

	res, err := explore.New(explore.Deps{Browser: site, Pause: pause}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
}

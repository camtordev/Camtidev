package explore_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// idleSite closes a session that nobody used for two minutes, and answers 404 to who has none.
type idleSite struct {
	*exploretest.Site
	clock *stepClock
}

func (s idleSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &idleTab{Tab: tab, site: s, used: s.clock.now}, err
}

type idleTab struct {
	explore.Tab
	site idleSite
	used time.Time
}

func (t *idleTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.site.clock.now.Sub(t.used) > 2*time.Minute {
		fresh, err := t.site.Site.Open(ctx)
		if err != nil {
			return explore.Page{}, err
		}
		t.Tab = fresh
	}
	t.used = t.site.clock.now
	page, err := t.Tab.Visit(ctx, url)
	if login := t.site.Base + t.site.LoginPath; page.URL == login && url != login {
		return explore.Page{URL: url, Status: 404}, err
	}
	return page, err
}

// CA-EXP-01.2: the roles take turns, and the session of the one that waits may end meanwhile. The pages that it asks
// for next are still its pages (Unify Store): here the page refuses with an error, not with the login.
func TestEXP01_2_SessionThatEndsWithoutUse(t *testing.T) {
	site := exploretest.DemoSite()
	in := adminInput()
	in.Roles = exploretest.DemoRoles()
	for i := range 60 {
		path := fmt.Sprintf("/informe-%02d", i)
		site.Pages[path] = exploretest.SitePage{Page: explore.Page{Title: path, Fingerprint: "fp:" + path}}
		in.Routes = append(in.Routes, path)
	}
	seller := in.Roles[1].Name // only this role finds /tardia, when the other has waited its whole turn
	site.Pages["/ventas"] = exploretest.SitePage{Roles: []string{seller}, Page: explore.Page{Title: "Ventas",
		Fingerprint: "fp:ventas", Elements: []explore.Element{exploretest.Link("Tardía", "/tardia")}}}
	site.Pages["/tardia"] = exploretest.SitePage{Page: explore.Page{Title: "Tardía", Fingerprint: "fp:tardia"}}
	in.Routes = append(in.Routes, "/ventas")
	clock := &stepClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: 2 * time.Second}

	in.LoginPath = site.LoginPath

	res, err := explore.New(explore.Deps{Browser: idleSite{site, clock}, Clock: clock}).
		Explore(context.Background(), in)

	require.NoError(t, err)
	assert.Empty(t, res.Report.Stopped)
	access := route(t, res.Report, "/tardia").Access
	for _, role := range in.Roles {
		assert.Equal(t, explore.AccessAllowed, access[role.Name], role.Name)
	}
}

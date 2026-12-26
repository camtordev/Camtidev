package explore_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// restarting is a site whose component is down from the first load of path until it was tried `until` times.
type restarting struct {
	*exploretest.Site
	path  string
	until int
	tries int
}

func (s *restarting) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &restartingTab{Tab: tab, site: s}, err
}

type restartingTab struct {
	explore.Tab
	site *restarting
}

func (t *restartingTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	down := t.site.tries > 0 || url == t.site.Base+t.site.path
	if down && t.site.tries < t.site.until {
		t.site.tries++
		return explore.Page{URL: url, Status: 502}, nil
	}
	return t.Tab.Visit(ctx, url)
}

func exploreRestarting(t *testing.T, until int) (*explore.Result, int) {
	t.Helper()
	pauses := 0
	site := &restarting{Site: formSite(), path: "/clientes", until: until}
	res, err := explore.New(explore.Deps{Browser: site,
		Pause: func(context.Context, time.Duration) error { pauses++; return nil }}).
		Explore(context.Background(), adminInput())
	require.NoError(t, err)
	return res, pauses
}

func statusOf(res *explore.Result, route string) explore.RouteStatus {
	for _, r := range res.Report.Routes {
		if r.Route == route {
			return r.Status
		}
	}
	return ""
}

// CA-EXP-05.1: a component that restarts after a probe brought it down is waited for, so its pages are not reported
// with the error of the gateway (Mybrary).
func TestEXP05_1_RestartingComponentIsWaitedFor(t *testing.T) {
	res, pauses := exploreRestarting(t, 3)
	assert.Equal(t, 3, pauses)
	assert.Equal(t, explore.StatusFunctional, statusOf(res, "/clientes"))
}

// A component that never comes back is waited for once, not on every page.
func TestEXP05_1_DownComponentIsWaitedForOnce(t *testing.T) {
	res, pauses := exploreRestarting(t, 1<<30)
	assert.Equal(t, 15, pauses)
	assert.Equal(t, explore.StatusError, statusOf(res, "/clientes"))
}

// CA-EXP-01.2: a declared logout is not opened: it would end the session of the role in the middle of its
// exploration (simple-django-login-and-register).
func TestEXP01_2_DeclaredLogoutIsNotVisited(t *testing.T) {
	site := formSite()
	in := adminInput()
	in.Routes = append(in.Routes, "/accounts/log-out", "/logout", "/logout/done")
	explored(t, site, in)
	assert.Zero(t, site.Visits("/accounts/log-out"))
	assert.Zero(t, site.Visits("/logout"))
	assert.NotZero(t, site.Visits("/logout/done"), "the page after the logout is a page like any other")
}

// hanging is a site where some pages never answer, as when their scripts do not end.
type hanging struct {
	*exploretest.Site
	hung  int
	hangs func(path string) bool
}

func (s *hanging) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &hangingTab{Tab: tab, site: s}, err
}

type hangingTab struct {
	explore.Tab
	site *hanging
}

func (t *hangingTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.site.hangs(strings.TrimPrefix(url, t.site.Base)) {
		t.site.hung++
		return explore.Page{}, fmt.Errorf("chrome: location: %w", context.DeadlineExceeded)
	}
	return t.Tab.Visit(ctx, url)
}

// CA-EXP-05.1: a page that never answers is reported as such and the exploration goes on; when nothing answers, it is
// the browser that failed.
func TestEXP05_1_PageThatHangs(t *testing.T) {
	site := &hanging{Site: formSite(), hangs: func(p string) bool { return p == "/clientes" }}
	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())
	require.NoError(t, err)
	assert.Equal(t, explore.StatusError, statusOf(res, "/clientes"))
	assert.Greater(t, len(res.Report.Routes), 1)
	assert.Equal(t, 1, site.hung, "it is not opened again")

	site = &hanging{Site: formSite(), hangs: func(p string) bool { return p != "/" && p != "/login" }}
	in := adminInput()
	in.Routes = []string{"/a", "/b", "/c", "/d", "/e"}
	_, err = explore.New(explore.Deps{Browser: site}).Explore(context.Background(), in)
	require.ErrorIs(t, err, explore.ErrBrowser)
}

// CA-EXP-05.1: a page that never answers has a state that the model accepts, with an identity: an empty one made the
// whole model invalid (django-locallibrary-tutorial).
func TestEXP05_1_StateOfAPageWithoutAnswer(t *testing.T) {
	site := exploretest.DemoSite()
	dead := site.Pages["/lenta"]
	dead.Page.Fingerprint = ""
	site.Pages["/lenta"] = dead

	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/lenta").Access["admin"])
	for _, s := range res.Model.Entities.States {
		assert.NotEmpty(t, s.Fingerprint, s.ID)
	}
}

// slashSite answers 404 to an address without the slash at its end, and does not send to the one that has it.
type slashSite struct{ *exploretest.Site }

func (s slashSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return slashTab{tab}, err
}

type slashTab struct{ explore.Tab }

func (t slashTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if !strings.HasSuffix(url, "/") {
		return explore.Page{URL: url, Status: 404, Title: "Not Found", Fingerprint: "fp:404"}, nil
	}
	page, err := t.Tab.Visit(ctx, strings.TrimSuffix(url, "/"))
	page.URL += "/"
	return page, err
}

// CA-EXP-01.2: an application that only answers with the slash at the end is explored as any other (Vesture).
func TestEXP01_2_AddressesWithASlashAtTheEnd(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages[""] = site.Pages["/panel"]

	res, err := explore.New(explore.Deps{Browser: slashSite{site}}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/clientes").Access["admin"])
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/admin/usuarios").Access["admin"])
}

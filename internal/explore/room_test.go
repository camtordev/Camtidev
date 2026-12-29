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
	"github.com/camtordev/bunji/internal/model"
)

// tabsSite is a system whose start page has twenty tabs, each one a state, a link that deletes and asks first, and a
// page that no link leads to.
func tabsSite() *exploretest.Site {
	start := explore.Page{Title: "Inicio", Fingerprint: "fp:i", Elements: []explore.Element{
		exploretest.Link("Ana", "/clientes/7"), exploretest.Link("Quitar", "/clientes/7/eliminar")}}
	start.Elements[1].Selector = "#quitar"
	clicks := map[string]exploretest.Click{"#quitar": {Path: "/clientes/7/eliminar"}}
	for i := range 20 {
		sel := fmt.Sprintf("#tab%d", i)
		start.Elements = append(start.Elements, tabEl(fmt.Sprintf("Mes %d", i), sel))
		clicks[sel] = exploretest.Click{Page: explore.Page{Title: "Inicio", Fingerprint: "fp:" + sel}}
	}
	public := func(title string) exploretest.SitePage {
		return exploretest.SitePage{Public: true, Page: explore.Page{Title: title, Fingerprint: "fp:" + title}}
	}
	return &exploretest.Site{Base: "http://demo.test", LoginPath: "/login", Landing: "/inicio", Home: "/inicio",
		Pages: map[string]exploretest.SitePage{
			"/inicio":     {Public: true, Page: start, Clicks: clicks},
			"/clientes/7": public("Ana"), "/clientes/7/eliminar": public("Eliminar"),
			"/clientes/7/notas": public("Notas"),
		}}
}

// HU-EXP-08: the limit of states keeps room for the pages that nobody has seen: the one that a deletion opens and the
// declared one that no link leads to come before the last tabs of a page already seen.
func TestEXP08_LimitKeepsRoomForUnseenPages(t *testing.T) {
	site := tabsSite()
	in := explore.Input{AnalysisKey: "demo", BaseURL: site.Base, Patterns: []string{"/clientes/{id}/notas"},
		Limits: explore.Limits{MaxStates: 10}}

	res, err := explore.New(explore.Deps{Browser: site, Resetter: exploretest.NewResetter(site)}).
		Explore(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, explore.StopMaxStates, res.Report.Stopped)
	assert.LessOrEqual(t, res.Report.States, 10)
	seen := map[string]bool{}
	for _, r := range res.Report.Routes {
		seen[r.Route] = r.Access[explore.AnonymousRole] == explore.AccessAllowed
	}
	assert.True(t, seen["/clientes/{id}/eliminar"], "the page that asks whether to delete")
	assert.True(t, seen["/clientes/{id}/notas"], "the page that no link leads to")
}

// HU-EXP-02: a menu whose links lead to the page itself, as the languages of a site, is the same menu on every page.
func TestEXP02_LanguageMenuIsOpenedOnce(t *testing.T) {
	site := exploretest.DemoSite()
	for _, path := range []string{site.Landing, "/clientes"} {
		page := site.Pages[path]
		page.Page.Elements = append(page.Page.Elements, button("", "#idioma", "menu"))
		page.Page.HiddenLinks = []explore.HiddenLink{
			{Href: "http://demo.test:81" + path + "?lang=de", Text: "Deutsch", Selector: "#de", Opener: "#idioma"},
			{Href: site.Base + path + "?lang=es", Text: "Español", Selector: "#es", Opener: "#idioma"}}
		open := page.Page
		open.Fingerprint += "+idioma"
		clicks := map[string]exploretest.Click{"#idioma": {Page: open}}
		for sel, c := range page.Clicks {
			clicks[sel] = c
		}
		page.Clicks = clicks
		site.Pages[path] = page
	}

	res := explored(t, site, adminInput())

	assert.Len(t, statesOf(res, model.StateMenu), 1)
}

// HU-EXP-01 (CA-EXP-01.2): the page that asks whether to delete is visited although no link leads to it now, since the
// link may depend on the data, and the data is put back after it.
func TestEXP01_2_DeclaredDeletionIsVisitedAndPutBack(t *testing.T) {
	site := tabsSite()
	start := site.Pages["/inicio"]
	start.Page.Elements = start.Page.Elements[:1]
	site.Pages["/inicio"] = start
	in := explore.Input{AnalysisKey: "demo", BaseURL: site.Base, Patterns: []string{"/clientes/{id}/eliminar"}}

	res, err := explore.New(explore.Deps{Browser: site, Resetter: exploretest.NewResetter(site)}).
		Explore(context.Background(), in)

	require.NoError(t, err)
	page := route(t, res.Report, "/clientes/{id}/eliminar")
	assert.Equal(t, explore.AccessAllowed, page.Access[explore.AnonymousRole])
	require.Len(t, res.Report.Resets, 1)
	assert.Equal(t, explore.ResetAfter, res.Report.Resets[0].When)
}

// HU-EXP-08: without a limit set by the developer, it grows with the declared routes and the roles.
func TestEXP08_LimitGrowsWithTheSystem(t *testing.T) {
	site := func() *exploretest.Site {
		s := &exploretest.Site{Base: "http://demo.test", LoginPath: "/login", Landing: "/p/a", Home: "/p/a",
			Pages: map[string]exploretest.SitePage{}}
		for _, name := range pageNames() {
			s.Pages["/p/"+name] = exploretest.SitePage{Public: true,
				Page: explore.Page{Title: name, Fingerprint: "fp:" + name}}
		}
		return s
	}
	in := explore.Input{AnalysisKey: "demo", BaseURL: "http://demo.test"}
	for _, name := range pageNames() {
		in.Routes = append(in.Routes, "/p/"+name)
	}

	whole := explored(t, site(), in)
	assert.Empty(t, whole.Report.Stopped)
	assert.Equal(t, len(in.Routes), whole.Report.States)

	in.Limits.MaxStates = explore.DefaultMaxStates
	assert.Equal(t, explore.StopMaxStates, explored(t, site(), in).Report.Stopped)
}

// pageNames returns more names than states has the default limit.
func pageNames() []string {
	var out []string
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'j'; b++ {
			out = append(out, string(a)+string(b))
		}
	}
	return append(out, "a")
}

// slowSite is a site whose clicks take a minute each, and the clock of the exploration.
type slowSite struct {
	*exploretest.Site
	now time.Time
}

func (s *slowSite) Now() time.Time { return s.now }

func (s *slowSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return slowTab{Tab: tab, site: s}, err
}

type slowTab struct {
	explore.Tab
	site *slowSite
}

func (t slowTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	t.site.now = t.site.now.Add(10 * time.Second)
	return t.Tab.Visit(ctx, url)
}

func (t slowTab) Click(ctx context.Context, selector string) (explore.Page, error) {
	t.site.now = t.site.now.Add(time.Minute)
	return t.Tab.Click(ctx, selector)
}

// HU-EXP-08: the limit of time keeps room for the pages that nobody has seen too (srmXhealthsync): the declared one
// that no link leads to comes before the last tabs of a page already seen.
func TestEXP08_TimeKeepsRoomForUnseenPages(t *testing.T) {
	site := &slowSite{Site: tabsSite(), now: time.Unix(1000, 0)}
	in := explore.Input{AnalysisKey: "demo", BaseURL: site.Base, Patterns: []string{"/clientes/{id}/notas"},
		Limits: explore.Limits{Timeout: 10 * time.Minute}}

	res, err := explore.New(explore.Deps{Browser: site, Clock: site}).Explore(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, explore.StopTimeout, res.Report.Stopped)
	assert.Equal(t, explore.AccessAllowed,
		route(t, res.Report, "/clientes/{id}/notas").Access[explore.AnonymousRole])
}

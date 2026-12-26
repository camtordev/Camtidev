package explore_test

import (
	"context"
	"fmt"
	"testing"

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
			{Href: site.Base + path + "?lang=de", Text: "Deutsch", Selector: "#de", Opener: "#idioma"},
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

package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// HU-EXP-02: the items of a dropdown whose script did not load (bluelog loads Bootstrap from a CDN the sandbox cannot
// reach) are in the document but not rendered. Their routes are visited directly, like the declared ones; a hidden
// link named like a deletion is never followed.
func TestEXP02_HiddenLinksAreVisitedButNotDeletions(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages[site.Landing]
	panel.Page.HiddenLinks = []explore.HiddenLink{
		{Href: site.Base + "/informes/ventas", Text: "Ventas"},
		{Href: site.Base + "/clientes/1/eliminar", Text: "Eliminar"},
		{Href: "https://cdn.example.org/x", Text: "Externo"},
	}
	site.Pages[site.Landing] = panel
	site.Pages["/informes/ventas"] = exploretest.SitePage{Page: explore.Page{Title: "Ventas", Fingerprint: "fp:ventas"}}

	res := explored(t, site, demoInput())

	ventas := route(t, res.Report, "/informes/ventas")
	assert.True(t, ventas.Linked, "it is in the interface, only hidden")
	assert.Equal(t, explore.StatusFunctional, ventas.Status)
	assert.Equal(t, explore.AccessAllowed, ventas.Access["admin"])
	assert.Zero(t, site.Visits("/clientes/1/eliminar"), "a hidden deletion is never visited")
	for _, r := range res.Report.Routes {
		require.NotContains(t, r.Route, "eliminar", "a hidden deletion is never visited")
		require.NotContains(t, r.Route, "cdn.example.org")
	}
}

// HU-EXP-02: the pages of a menu that could not be opened, because its script comes from the Internet, are reached in
// the model as a person does: opening the menu that the page declares, and then its item. The navigation is on every
// page and is recorded once for each role (fredbet had 57 pages, and a way to 11).
func TestEXP02_WayThroughAClosedMenu(t *testing.T) {
	site := exploretest.DemoSite()
	toggle := explore.Element{Role: "button", Name: "Informes", Tag: "a", Popup: "menu", Selector: "#informes"}
	items := []explore.HiddenLink{{Href: site.Base + "/informes/ventas", Text: "Ventas", Selector: "#ventas",
		Opener: "#informes"}, {Href: site.Base + "/informes/stock", Text: "Stock", Selector: "#stock"}}
	for _, path := range []string{site.Landing, "/clientes"} {
		page := site.Pages[path]
		page.Page.Elements = append(page.Page.Elements, toggle)
		page.Page.HiddenLinks = items
		site.Pages[path] = page
	}
	for _, path := range []string{"/informes/ventas", "/informes/stock"} {
		site.Pages[path] = exploretest.SitePage{Page: explore.Page{Title: path, Fingerprint: "fp:" + path}}
	}

	m := explored(t, site, adminInput()).Model.Entities

	screens, kinds, opened := map[string]string{}, map[string]model.StateKind{}, 0
	routes := map[string]string{}
	for _, s := range m.Screens {
		routes[s.ID] = s.Route
	}
	for _, s := range m.States {
		screens[s.ID], kinds[s.ID] = routes[s.Screen], s.Kind
		if s.Kind == model.StateMenu {
			opened++
		}
	}
	ways := []string{}
	for _, tr := range m.Transitions {
		if kinds[tr.From] == model.StateMenu {
			ways = append(ways, screens[tr.From]+" > "+screens[tr.To])
		}
	}
	assert.Equal(t, 1, opened, "one menu, although it is on two pages")
	assert.Equal(t, []string{site.Landing + " > /informes/ventas"}, ways, "without an opener there is no way to tell")
}

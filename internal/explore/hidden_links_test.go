package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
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

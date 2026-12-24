package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// HU-EXP-01 (CA-EXP-01.2): a declared route with a parameter that no link reaches is visited with a value that another
// route showed (/clientes/7 gives 7). One that no value opens leaves no trace, and one that needs a secret, deletes or
// closes the session is not tried.
func TestEXP01_2_DeclaredPatternsAreVisitedWithSeenValues(t *testing.T) {
	site := &exploretest.Site{Base: "http://demo.test", LoginPath: "/login", Landing: "/panel",
		Home: "/inicio", Pages: map[string]exploretest.SitePage{
			"/inicio": {Public: true, Page: explore.Page{Title: "Inicio", Fingerprint: "fp:i",
				Elements: []explore.Element{exploretest.Link("Ana", "/clientes/7")}}},
			"/clientes/7": {Public: true, Page: explore.Page{Title: "Ana", Fingerprint: "fp:c"}},
			"/admin/cliente/7/notas": {Public: true, Page: explore.Page{Title: "Notas", Fingerprint: "fp:n",
				Elements: []explore.Element{exploretest.Link("Ayuda", "/ayuda")}}},
			"/ayuda": {Public: true, Page: explore.Page{Title: "Ayuda", Fingerprint: "fp:a"}},
		}}

	res := explored(t, site, explore.Input{AnalysisKey: "demo", BaseURL: "http://demo.test", Patterns: []string{
		"/admin/cliente/{id}/notas", "/reset/{id}", "/clientes/{id}/eliminar", "/informes/{id}"}})

	notes := route(t, res.Report, "/admin/cliente/{id}/notas")
	assert.Equal(t, "/admin/cliente/7/notas", notes.Sample)
	assert.Equal(t, explore.StatusUnreachable, notes.Status, "no link leads to it")
	assert.Equal(t, explore.AccessAllowed, notes.Access[explore.AnonymousRole])
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/ayuda").Access[explore.AnonymousRole])
	for _, r := range res.Report.Routes {
		assert.NotContains(t, []string{"/reset/{id}", "/informes/{id}", "/clientes/{id}/eliminar"}, r.Route)
	}
	assert.Zero(t, site.Visits("/reset/1"))
	assert.Zero(t, site.Visits("/clientes/7/eliminar"))
	assert.NotZero(t, site.Visits("/informes/1"))
}

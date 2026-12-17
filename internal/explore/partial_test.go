package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// TestREG02_2_PartialRunExploresOnlyTheAffectedScreens: a regeneration that affects the customers visits only
// their routes; the rest of the system is not visited (CA-REG-02.2).
func TestREG02_2_PartialRunExploresOnlyTheAffectedScreens(t *testing.T) {
	site := exploretest.DemoSite()
	in := demoInput()
	in.Only = []string{"/clientes", "/clientes/{customer}"}
	res := explored(t, site, in)

	assert.Positive(t, site.Visits("/clientes"))
	assert.Positive(t, site.Visits("/clientes/1")+site.Visits("/clientes/2"), "the detail is reached by its link")
	for _, p := range []string{"/reporte", "/graficos", "/mapa", "/admin/usuarios", "/oculta", "/clientes/nuevo",
		"/clientes/1/editar"} {
		assert.Zero(t, site.Visits(p), p)
	}
	var routes []string
	for _, r := range res.Report.Routes {
		routes = append(routes, r.Route)
	}
	assert.ElementsMatch(t, []string{"/login", "/clientes", "/clientes/{id}"}, routes,
		"the login page is always visited")
	assert.Equal(t, []string{"/clientes", "/clientes/{customer}"}, res.Report.Partial)
	for _, s := range res.Model.Entities.Screens {
		assert.Contains(t, []string{"/clientes", "/clientes/{id}", "/login", "/panel"}, s.Route)
	}
	require.Len(t, res.Report.Logins, 2, "every role still logs in")
}

// Without Only the run explores everything, as before.
func TestREG02_2_FullRunWithoutOnly(t *testing.T) {
	site := exploretest.DemoSite()
	res := explored(t, site, demoInput())
	assert.Positive(t, site.Visits("/reporte"))
	assert.Empty(t, res.Report.Partial)
}

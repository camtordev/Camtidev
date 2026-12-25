package explore_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// CA-EXP-05.1: a declared search fails when it is opened without its words, and works from its form: it is judged by
// how the system uses it. One that nobody uses, and fails, keeps its error (tech-blog, OnlineShop, Django-WebApp).
func TestEXP05_1_RouteThatNeedsItsParameters(t *testing.T) {
	site := exploretest.DemoSite()
	fails := exploretest.SitePage{Page: explore.Page{Title: "Error", Fingerprint: "fp:error", Status: 500}}
	site.Pages["/buscar"], site.Pages["/informe"] = fails, fails
	site.Pages["/buscar?q=x"] = exploretest.SitePage{Page: explore.Page{Title: "Resultados", Fingerprint: "fp:found"}}
	list := site.Pages["/clientes"]
	box := exploretest.Input("Buscar", "q", "text", "form.search", false)
	button := exploretest.Button("Buscar", "form.search")
	list.Page.Elements = append(list.Page.Elements, box, button)
	list.Forms = map[string]exploretest.Form{button.Selector: {Next: "/buscar?q=x"}}
	site.Pages["/clientes"] = list
	in := adminInput()
	in.Routes = append(in.Routes, "/buscar", "/informe")

	res := explored(t, site, in)

	found := route(t, res.Report, "/buscar")
	assert.Equal(t, explore.StatusFunctional, found.Status, found.Problems)
	assert.True(t, strings.HasPrefix(found.Sample, "/buscar?"), found.Sample)
	assert.Equal(t, explore.StatusError, route(t, res.Report, "/informe").Status)
}

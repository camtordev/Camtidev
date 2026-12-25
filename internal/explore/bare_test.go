package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

// needySite sends to the list the visits to a page that needs its words, and always the ones to another one.
type needySite struct{ *exploretest.Site }

func (s needySite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return needyTab{Tab: tab, base: s.Base}, err
}

type needyTab struct {
	explore.Tab
	base string
}

func (t needyTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if strings.HasSuffix(url, "/buscar") || strings.Contains(url, "/vetado") {
		url = t.base + "/clientes"
	}
	return t.Tab.Visit(ctx, url)
}

// CA-EXP-01.2: a search that goes to another page without its words does not refuse the user who can use it; one that
// sends the user away with them too does (E-Shop-Using-PHP).
func TestEXP01_2_RedirectWithoutParametersIsNotARefusal(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/buscar?q=x"] = exploretest.SitePage{Page: explore.Page{Title: "Hallado", Fingerprint: "fp:found"}}
	site.Pages["/vetado?q=x"] = exploretest.SitePage{Page: explore.Page{Title: "Otro", Fingerprint: "fp:other"}}
	list := site.Pages["/clientes"]
	list.Forms = map[string]exploretest.Form{}
	for _, name := range []string{"buscar", "vetado"} {
		button := exploretest.Button("Buscar", "form."+name)
		button.Selector += "." + name
		list.Page.Elements = append(list.Page.Elements,
			exploretest.Input("Buscar", "q", "text", "form."+name, false), button)
		list.Forms[button.Selector] = exploretest.Form{Next: "/" + name + "?q=x"}
	}
	site.Pages["/clientes"] = list
	in := adminInput()
	in.Routes = append(in.Routes, "/buscar", "/vetado")

	res, err := explore.New(explore.Deps{Browser: needySite{site}}).Explore(
		context.Background(), in)

	require.NoError(t, err)

	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/buscar").Access["admin"])
	assert.Equal(t, explore.AccessDenied, route(t, res.Report, "/vetado").Access["admin"])
}

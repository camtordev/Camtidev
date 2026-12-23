package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// HU-EXP-01 (CA-EXP-01.1): a public home page that links to a login page away from /login, as flasky's
// "Hello, Stranger!" links to /auth/login. The roles log in through that link.
func TestEXP01_1_LoginThroughTheLinkOfAPublicHomePage(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/auth/login"] = site.Pages[site.LoginPath]
	delete(site.Pages, site.LoginPath)
	site.LoginPath = "/auth/login"
	site.Home = "/inicio"
	home := explore.Page{Title: "Inicio", Fingerprint: "fp:inicio", Elements: []explore.Element{
		exploretest.Link("Acerca de", "/acerca"), exploretest.Link("Log In", "/auth/login")}}
	site.Pages["/inicio"] = exploretest.SitePage{Public: true, Page: home}

	res := explored(t, site, demoInput())

	require.Len(t, res.Report.Logins, 2)
	for _, l := range res.Report.Logins {
		assert.True(t, l.OK, "%s: %s", l.Role, l.Error)
	}
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/admin/usuarios").Access["admin"])
}

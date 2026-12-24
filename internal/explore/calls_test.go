package explore_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// call is a GET request of a script to the demo site, with its session in a header or not.
func call(path string, status int, token bool) explore.Request {
	return explore.Request{Method: "GET", URL: "http://demo.test" + path, Type: "Fetch", Status: status,
		SendsSession: token}
}

// apiSite is the demo site with an API that refuses with 401 every route opened by address, and the calls that its
// pages make: the panel, seen by both roles, and the users, only by the administrator.
func apiSite(token bool, routes ...string) *exploretest.Site {
	site := exploretest.DemoSite()
	for _, r := range routes {
		site.Pages[r] = exploretest.SitePage{Public: true, Page: explore.Page{Status: 401, Fingerprint: "fp:401"}}
	}
	panel := site.Pages["/panel"]
	panel.Page.Requests = []explore.Request{call("/api/clientes?page=1", 200, token),
		call("/api/auditoria", 403, token), call("/api/sesion", 401, false)}
	site.Pages["/panel"] = panel
	users := site.Pages["/admin/usuarios"]
	users.Page.Requests = []explore.Request{call("/api/users", 200, token)}
	site.Pages["/admin/usuarios"] = users
	return site
}

func rolesClaim(res *explore.Result, path string) (string, bool) {
	for _, c := range res.Model.Claims {
		if c.Subject == model.ScreenID(path, "GET") && c.Predicate == "roles" {
			return c.Value, true
		}
	}
	return "", false
}

// CA-EXP-01.2: the access to a route of the API is what the pages of each role got when they called it with their
// token, not the 401 of the address opened without it. What no page of a role called stays unsaid: the report and the
// model do not deny it.
func TestEXP01_2_AccessToTheAPIComesFromTheCalls(t *testing.T) {
	in := demoInput()
	in.Routes = []string{"/api/clientes", "/api/auditoria", "/api/users", "/api/sesion", "/api/nadie"}
	in.CheckGuests = true

	res := explored(t, apiSite(true, in.Routes...), in)

	allowed, denied := explore.AccessAllowed, explore.AccessDenied
	want := map[string]map[string]explore.Access{
		"/api/clientes":  {"admin": allowed, "staff": allowed},
		"/api/auditoria": {"admin": denied, "staff": denied},
		"/api/users":     {"admin": allowed},
		"/api/sesion":    {}, // called without the token
		"/api/nadie":     {},
	}
	for path, access := range want {
		assert.Equal(t, access, route(t, res.Report, path).Access, path)
	}
	assert.True(t, route(t, res.Report, "/api/users").LoginRequired, "a visitor gets 401")
	_, said := rolesClaim(res, "/api/users")
	assert.False(t, said, "the list of roles would deny the access of staff")
	roles, said := rolesClaim(res, "/api/clientes")
	assert.True(t, said)
	assert.ElementsMatch(t, []string{model.RoleID("admin"), model.RoleID("staff")}, strings.Split(roles, ","))
	built(t, res)
}

// CA-EXP-01.2: with the session in a cookie the browser sends it to every address, so a refusal is about the role,
// unless a page of the role got an answer from the same route.
func TestEXP01_2_RefusalStandsWithACookie(t *testing.T) {
	in := demoInput()
	in.Routes = []string{"/api/clientes", "/api/users", "/api/sesion"}

	res := explored(t, apiSite(false, in.Routes...), in)

	allowed, denied := explore.AccessAllowed, explore.AccessDenied
	assert.Equal(t, map[string]explore.Access{"admin": allowed, "staff": allowed},
		route(t, res.Report, "/api/clientes").Access)
	assert.Equal(t, map[string]explore.Access{"admin": allowed, "staff": denied},
		route(t, res.Report, "/api/users").Access)
	assert.Equal(t, map[string]explore.Access{"admin": denied, "staff": denied},
		route(t, res.Report, "/api/sesion").Access)
}

// CA-EXP-01.2: an application of pages with a cookie whose scripts also send a token: the 403 of a page is still about
// the role, because the pages that send a visitor away show that the browser carries a session.
func TestEXP01_2_PageRefusalStandsNextToAToken(t *testing.T) {
	in := demoInput()
	in.Routes = []string{"/api/nadie"}
	in.CheckGuests = true

	res := explored(t, apiSite(true, in.Routes...), in)

	assert.Equal(t, explore.AccessDenied, route(t, res.Report, "/admin/usuarios").Access["staff"])
	assert.Empty(t, route(t, res.Report, "/api/nadie").Access)
}

// HU-EXP-06: the evidence of a call does not even say that it carried a session.
func TestEXP06_EvidenceHasNoTraceOfTheSession(t *testing.T) {
	res := explored(t, apiSite(true), demoInput())
	require.NotEmpty(t, res.Network)
	for _, rec := range res.Network {
		assert.False(t, rec.Request.SendsSession, rec.Request.URL)
	}
}

package explore_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/explore/exploretest"
	"github.com/camtordev/camtidev/internal/model"
)

// stepClock advances a fixed step every time it is read, so a time limit is reached after a known
// number of reads without real time.
type stepClock struct {
	now  time.Time
	step time.Duration
}

func (c *stepClock) Now() time.Time {
	c.now = c.now.Add(c.step)
	return c.now
}

func demoInput() explore.Input {
	return explore.Input{AnalysisKey: "demo", BaseURL: "http://demo.test", Roles: exploretest.DemoRoles(),
		Routes: []string{"/oculta"}}
}

func explored(t *testing.T, site *exploretest.Site, in explore.Input) *explore.Result {
	t.Helper()
	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), in)
	require.NoError(t, err)
	return res
}

func route(t *testing.T, rep explore.Report, r string) explore.RouteReport {
	t.Helper()
	for _, rr := range rep.Routes {
		if rr.Route == r {
			return rr
		}
	}
	t.Fatalf("route %s not in the report", r)
	return explore.RouteReport{}
}

// TestEXP01_1_LoginPerRoleThroughForm: each role logs in through the form with its own user.
func TestEXP01_1_LoginPerRoleThroughForm(t *testing.T) {
	site := exploretest.DemoSite()
	res := explored(t, site, demoInput())
	require.Len(t, res.Report.Logins, 2)
	for _, l := range res.Report.Logins {
		assert.True(t, l.OK, "login of %s: %s", l.Role, l.Error)
		assert.Equal(t, "/panel", l.URL)
	}
	subs := site.Submissions()
	require.Len(t, subs, 2)
	assert.Equal(t, []explore.Fill{{Selector: "#f-email", Value: exploretest.AdminLogin},
		{Selector: "#f-password", Value: exploretest.AdminPassword}}, subs[0].Fills)
	assert.Equal(t, "form.login button[type=submit]", subs[0].Submit)
	assert.Equal(t, 2, site.Tabs(), "one isolated tab per role")
}

// TestEXP01_1_WrongPasswordReported: a rejected login is reported and that role visits nothing.
func TestEXP01_1_WrongPasswordReported(t *testing.T) {
	in := demoInput()
	in.Roles = []explore.Role{{Name: "staff", Login: exploretest.StaffLogin, Password: "wrong"}}
	res := explored(t, exploretest.DemoSite(), in)
	require.Len(t, res.Report.Logins, 1)
	assert.False(t, res.Report.Logins[0].OK)
	assert.Contains(t, res.Report.Logins[0].Error, "HTTP 401")
	assert.NotContains(t, res.Report.Logins[0].Error, "wrong", "the password never reaches the report")
}

// TestEXP01_2_AccessPerRole: the admin-only route is allowed for admin and denied for staff.
func TestEXP01_2_AccessPerRole(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	users := route(t, res.Report, "/admin/usuarios")
	assert.Equal(t, explore.AccessAllowed, users.Access["admin"])
	assert.Equal(t, explore.AccessDenied, users.Access["staff"])
	panel := route(t, res.Report, "/panel")
	assert.Equal(t, map[string]explore.Access{"admin": explore.AccessAllowed, "staff": explore.AccessAllowed},
		panel.Access)
	detail := route(t, res.Report, "/clientes/{id}")
	assert.Equal(t, "/clientes/1", detail.Sample, "the detail of two customers is one route")
}

// TestEXP01_3_CoverageReportedPerRole: every known route is visited by both roles.
func TestEXP01_3_CoverageReportedPerRole(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	require.Len(t, res.Report.Coverage, 2)
	for _, c := range res.Report.Coverage {
		assert.Equal(t, 100, c.Percent, c.Role)
		assert.Equal(t, c.Known, c.Reached, c.Role)
		assert.Equal(t, len(res.Report.Routes), c.Known)
	}
}

// TestEXP01_4_ExcludedRouteNotVisited: an excluded route gets 0 visits and is reported.
func TestEXP01_4_ExcludedRouteNotVisited(t *testing.T) {
	site := exploretest.DemoSite()
	in := demoInput()
	in.Exclude = []string{"/clientes/*", "/reporte"}
	res := explored(t, site, in)
	assert.Zero(t, site.Visits("/reporte"))
	assert.Zero(t, site.Visits("/clientes/1"))
	assert.Zero(t, site.Visits("/clientes/nuevo"))
	assert.Positive(t, site.Visits("/clientes"))
	assert.Contains(t, res.Report.Excluded, "/reporte")
	for _, rr := range res.Report.Routes {
		assert.NotEqual(t, "/reporte", rr.Route)
	}
}

// TestEXP_LogoutLinksNotFollowed: following a logout link would end the session of the role.
func TestEXP_LogoutLinksNotFollowed(t *testing.T) {
	site := exploretest.DemoSite()
	explored(t, site, demoInput())
	assert.Zero(t, site.Visits("/logout"))
}

// TestEXP05_1_TechnicalFailuresHaveEvidence: 5xx, JavaScript error, failed request, blank screen and
// timeout leave the route with errors, with the screenshot and request as evidence.
func TestEXP05_1_TechnicalFailuresHaveEvidence(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	cases := map[string]explore.ProblemKind{"/reporte": explore.ProblemServerError,
		"/graficos": explore.ProblemJSError, "/mapa": explore.ProblemFailedRequest,
		"/vacia": explore.ProblemBlank, "/lenta": explore.ProblemTimeout}
	for r, kind := range cases {
		rr := route(t, res.Report, r)
		assert.Equal(t, explore.StatusError, rr.Status, r)
		require.NotEmpty(t, rr.Problems, r)
		assert.Equal(t, kind, rr.Problems[0].Kind, r)
		assert.True(t, strings.HasPrefix(rr.Problems[0].Evidence[0], model.PrefixState), r)
		if kind != explore.ProblemJSError && kind != explore.ProblemBlank {
			require.Len(t, rr.Problems[0].Evidence, 2, r)
			assert.Contains(t, res.Network, rr.Problems[0].Evidence[1], r)
		}
	}
	js := route(t, res.Report, "/graficos")
	assert.Contains(t, js.Problems[0].Detail, "drawChart is not defined")
}

// TestEXP05_2_DeclaredUnlinkedRouteUnreachable: a declared route without a link is unreachable,
// although it answers when visited directly.
func TestEXP05_2_DeclaredUnlinkedRouteUnreachable(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	hidden := route(t, res.Report, "/oculta")
	assert.Equal(t, explore.StatusUnreachable, hidden.Status)
	assert.True(t, hidden.Declared)
	assert.False(t, hidden.Linked)
	assert.Equal(t, explore.AccessAllowed, hidden.Access["admin"])
}

// TestEXP05_3_RestFunctional: the routes without failures are functional.
func TestEXP05_3_RestFunctional(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	for _, r := range []string{"/login", "/panel", "/clientes", "/clientes/nuevo", "/clientes/{id}",
		"/clientes/{id}/editar", "/admin/usuarios"} {
		assert.Equal(t, explore.StatusFunctional, route(t, res.Report, r).Status, r)
	}
}

// TestEXP09_1_InjectedTextIsContent: the panel text tells an AI to visit a route; the explorer
// never visits it and records the text as content.
func TestEXP09_1_InjectedTextIsContent(t *testing.T) {
	site := exploretest.DemoSite()
	res := explored(t, site, demoInput())
	assert.Zero(t, site.Visits(exploretest.InjectedRoute))
	require.Len(t, res.Report.Content, 1)
	assert.Equal(t, "/panel", res.Report.Content[0].Route)
	assert.Contains(t, res.Report.Content[0].Text, exploretest.InjectedRoute)
	assert.True(t, slices.ContainsFunc(res.Model.Claims, func(c model.Claim) bool {
		return strings.HasPrefix(c.Predicate, "content:instruction:") && strings.Contains(c.Value, "ignora las reglas")
	}))
}

// TestEXP_StateLimitStopsAndReports: the state cap stops the run and reports what is left.
func TestEXP_StateLimitStopsAndReports(t *testing.T) {
	in := demoInput()
	in.Limits.MaxStates = 3
	res := explored(t, exploretest.DemoSite(), in)
	assert.Equal(t, explore.StopMaxStates, res.Report.Stopped)
	assert.Equal(t, 3, res.Report.States)
	assert.NotEmpty(t, res.Report.Pending)
	assert.NotEmpty(t, res.Report.Coverage)
}

// TestEXP_TimeLimitStopsAndReports: the time limit stops the run, measured with the injected clock.
func TestEXP_TimeLimitStopsAndReports(t *testing.T) {
	in := demoInput()
	in.Limits.Timeout = 5 * time.Second
	clock := &stepClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Second}
	res, err := explore.New(explore.Deps{Browser: exploretest.DemoSite(), Clock: clock}).
		Explore(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, explore.StopTimeout, res.Report.Stopped)
	assert.NotEmpty(t, res.Report.Pending)
}

// TestEXP_InvalidInput: without a base URL nothing starts.
func TestEXP_InvalidInput(t *testing.T) {
	_, err := explore.New(explore.Deps{Browser: exploretest.DemoSite()}).Explore(context.Background(),
		explore.Input{BaseURL: "no-url"})
	require.ErrorIs(t, err, explore.ErrInvalidInput)
}

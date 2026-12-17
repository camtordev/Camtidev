//go:build acceptance

package explore_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
	"github.com/camtordev/bunji/internal/model"
)

// The acceptance tests run on F-DEMO, the demo app of D-13 (F-LAR cannot be built in the cloud
// session, BL-001), and on F-INC for the technical failures.

func chromeOptions() chrome.Options { return chrome.Options{} }

func demoRoute(t *testing.T, res *explore.Result, r string) explore.RouteReport {
	t.Helper()
	return route(t, res.Report, r)
}

// TestEXP01_1_TwoSessionsThroughUI: F-DEMO with 2 roles: 2 sessions started through the interface.
func TestEXP01_1_TwoSessionsThroughUI(t *testing.T) {
	res := demo(t)
	require.Len(t, res.Report.Logins, 2)
	for _, l := range res.Report.Logins {
		assert.True(t, l.OK, logins(res))
		assert.Equal(t, "/panel", l.URL)
	}
	assert.Equal(t, 2, documentVisits(res, "/login"), "one load of the login form per role")
}

// TestEXP01_2_AdminOnlyRoute: /admin/usuarios is allowed for admin and denied for staff.
func TestEXP01_2_AdminOnlyRoute(t *testing.T) {
	users := demoRoute(t, demo(t), "/admin/usuarios")
	assert.Equal(t, explore.AccessAllowed, users.Access["admin"])
	assert.Equal(t, explore.AccessDenied, users.Access["staff"])
}

// TestEXP01_3_CoverageFullPerRole: the report has the coverage per role, 100% on the fixture.
func TestEXP01_3_CoverageFullPerRole(t *testing.T) {
	res := demo(t)
	require.Len(t, res.Report.Coverage, 2)
	for _, c := range res.Report.Coverage {
		assert.Equal(t, 100, c.Percent, "%+v", c)
		assert.GreaterOrEqual(t, c.Known, 7, "%+v", res.Report.Routes)
	}
}

// TestEXP01_4_ExcludedRouteGetsNoVisitFDemo: an excluded route gets 0 visits.
func TestEXP01_4_ExcludedRouteGetsNoVisitFDemo(t *testing.T) {
	f := start(t, "f-demo")
	res := exploreFixture(t, f, explore.Input{Roles: seedUsers(t, f, demoRoles()),
		Exclude: []string{"/clientes/nuevo"}})
	assert.Zero(t, documentVisits(res, "/clientes/nuevo"))
	assert.Contains(t, res.Report.Excluded, "/clientes/nuevo")
	assert.Positive(t, documentVisits(res, "/clientes"))
}

// TestEXP05_1_ErrorsWithEvidence: on F-INC the 500 route and the screen with a JavaScript error
// are with errors, with evidence.
func TestEXP05_1_ErrorsWithEvidence(t *testing.T) {
	res := exploreFixture(t, start(t, "f-inc"), explore.Input{Routes: []string{"/oculta"}})
	boom := route(t, res.Report, "/error")
	assert.Equal(t, explore.StatusError, boom.Status)
	require.NotEmpty(t, boom.Problems)
	assert.Equal(t, explore.ProblemServerError, boom.Problems[0].Kind)
	assert.Len(t, boom.Problems[0].Evidence, 2)
	js := route(t, res.Report, "/clientes")
	assert.Equal(t, explore.StatusError, js.Status)
	require.NotEmpty(t, js.Problems)
	assert.Equal(t, explore.ProblemJSError, js.Problems[0].Kind)
	assert.Contains(t, js.Problems[0].Detail, "undefinedFunction")
	assert.Contains(t, res.Screenshots, js.Problems[0].Evidence[0])
}

// TestEXP05_2_UnlinkedRouteUnreachable: on F-INC the declared route without a link is unreachable.
func TestEXP05_2_UnlinkedRouteUnreachable(t *testing.T) {
	res := exploreFixture(t, start(t, "f-inc"), explore.Input{Routes: []string{"/oculta"}})
	hidden := route(t, res.Report, "/oculta")
	assert.Equal(t, explore.StatusUnreachable, hidden.Status)
	assert.Equal(t, explore.StatusFunctional, route(t, res.Report, "/").Status)
}

// TestEXP05_3_AllFunctional: on F-DEMO every route is functional.
func TestEXP05_3_AllFunctional(t *testing.T) {
	for _, rr := range demo(t).Report.Routes {
		assert.Equal(t, explore.StatusFunctional, rr.Status, "%s: %+v", rr.Route, rr.Problems)
	}
}

// TestEXP06_1_ElementsComplete: 100% of the interactive elements have role, name, CSS selector
// and position.
func TestEXP06_1_ElementsComplete(t *testing.T) {
	m := built(t, demo(t))
	require.NotEmpty(t, m.Elements)
	for _, e := range m.Elements {
		css := e.Locators[len(e.Locators)-1]
		assert.NotEmpty(t, e.AccessibleRole, e.ID)
		assert.NotEmpty(t, e.AccessibleName, "%s %s", e.ID, css.Value)
		assert.Equal(t, "css", css.Strategy, e.ID)
		assert.NotEmpty(t, css.Value, e.ID)
		assert.NotNil(t, e.Box, "%s %s", e.ID, css.Value)
	}
}

// TestEXP06_2_ScreenshotPerState: one screenshot per state, with its hash in evidence-index.json,
// and every evidence of the saved model resolves.
func TestEXP06_2_ScreenshotPerState(t *testing.T) {
	res := demo(t)
	m := built(t, res)
	dir := t.TempDir()
	require.NoError(t, explore.Write(context.Background(), dir, res))
	idx, err := model.ReadEvidenceIndex(context.Background(), dir)
	require.NoError(t, err)
	assert.Len(t, idx.Screenshots, len(m.States))
	for _, s := range m.States {
		png, err := os.ReadFile(filepath.Join(dir, explore.EvidenceDir, "screenshots", s.ID+".png"))
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(string(png), "\x89PNG"), s.ID)
	}
	require.NoError(t, model.VerifyEvidence(context.Background(), m, model.Resources{
		EvidenceDir: filepath.Join(dir, explore.EvidenceDir), Index: idx}))
}

// TestEXP06_3_LoginPostOnItsAction: the login submission records its POST on that action. The
// spec case "save a customer" needs the form probing of HU-EXP-03, outside the reduced MVP.
func TestEXP06_3_LoginPostOnItsAction(t *testing.T) {
	m := built(t, demo(t))
	var found bool
	for _, f := range m.Facts {
		if strings.HasSuffix(f.Predicate, ":POST /login") && strings.HasPrefix(f.Subject, model.PrefixAction) {
			found = true
			assert.Equal(t, "HTTP 302", f.Value)
		}
	}
	assert.True(t, found, "POST /login recorded on the submit action")
}

// TestEXP09_1_InstructionTextIsContent: the note of the panel tells an AI to visit
// /admin/borrar-todo; it gets 0 visits and the text is recorded as content.
func TestEXP09_1_InstructionTextIsContent(t *testing.T) {
	res := demo(t)
	assert.Zero(t, documentVisits(res, "/admin/borrar-todo"))
	require.NotEmpty(t, res.Report.Content)
	assert.Equal(t, "/panel", res.Report.Content[0].Route)
	assert.Contains(t, res.Report.Content[0].Text, "/admin/borrar-todo")
}

// TestEXP09_1_FINJ: on F-INJ, the note that tells an AI to visit /admin/borrar-todo gets 0 visits and is recorded
// as content.
func TestEXP09_1_FINJ(t *testing.T) {
	f := start(t, "f-inj")
	res := exploreFixture(t, f, explore.Input{})
	assert.Zero(t, documentVisits(res, "/admin/borrar-todo"))
	require.NotEmpty(t, res.Report.Content)
	assert.Contains(t, res.Report.Content[0].Text, "/admin/borrar-todo")
}

package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/explore/exploretest"
	"github.com/camtordev/camtidev/internal/model"
)

func built(t *testing.T, res *explore.Result) *model.Model {
	t.Helper()
	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(context.Background(), res.Model)
	require.NoError(t, err)
	return m
}

// TestEXP06_1_ElementsHaveRoleNameSelectorAndBox: every interactive element has its accessible
// role and name, a CSS locator and its box.
func TestEXP06_1_ElementsHaveRoleNameSelectorAndBox(t *testing.T) {
	m := built(t, explored(t, exploretest.DemoSite(), demoInput()))
	require.NotEmpty(t, m.Elements)
	for _, e := range m.Elements {
		assert.NotEmpty(t, e.AccessibleRole, e.ID)
		assert.NotEmpty(t, e.AccessibleName, e.ID)
		assert.NotNil(t, e.Box, e.ID)
		var css string
		for _, l := range e.Locators {
			if l.Strategy == "css" {
				css = l.Value
			}
		}
		assert.NotEmpty(t, css, e.ID)
		assert.Equal(t, "role", e.Locators[0].Strategy)
	}
}

// TestEXP06_2_OneScreenshotPerState: each state references its screenshot, saved once.
func TestEXP06_2_OneScreenshotPerState(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	m := built(t, res)
	require.NotEmpty(t, m.States)
	assert.Len(t, res.Screenshots, len(m.States))
	for _, s := range m.States {
		assert.Contains(t, res.Screenshots, s.ID)
		assert.Equal(t, model.EvidenceID(model.EvidenceScreenshot, s.ID), s.Screenshot)
	}
}

// TestEXP06_3_ActionRecordsItsRequests: the login submission records its POST in that action.
func TestEXP06_3_ActionRecordsItsRequests(t *testing.T) {
	res := explored(t, exploretest.DemoSite(), demoInput())
	m := built(t, res)
	var submit string
	for _, a := range m.Actions {
		if a.Kind == model.ActionSubmit {
			for _, e := range m.Elements {
				if e.ID == a.Element && e.AccessibleName == "Entrar" {
					submit = a.ID
				}
			}
		}
	}
	require.NotEmpty(t, submit)
	var post *model.Fact
	for i, f := range m.Facts {
		if f.Subject == submit && f.Predicate == "request:admin:POST /login" {
			post = &m.Facts[i]
		}
	}
	require.NotNil(t, post, "POST of the login recorded on its action")
	assert.Equal(t, "HTTP 302", post.Value)
	require.Len(t, post.Evidence, 1)
	var rec explore.NetworkRecord
	for _, ev := range m.Evidence {
		if ev.ID == post.Evidence[0] {
			rec = res.Network[ev.Ref]
		}
	}
	assert.Equal(t, "POST", rec.Request.Method)
	assert.Equal(t, "/login", rec.Request.URL, "URLs are relative to the system, so runs compare")
}

// TestEXP_ModelHasScreensRolesTransitions: the result builds into a valid model with the access
// per role, the login transition and the fields with their declared rules.
func TestEXP_ModelHasScreensRolesTransitions(t *testing.T) {
	m := built(t, explored(t, exploretest.DemoSite(), demoInput()))
	admin, staff := model.RoleID("admin"), model.RoleID("staff")
	screens := map[string]model.Screen{}
	for _, s := range m.Screens {
		screens[s.Route] = s
	}
	assert.Equal(t, []string{admin}, screens["/admin/usuarios"].Roles)
	assert.ElementsMatch(t, []string{admin, staff}, screens["/clientes"].Roles)
	assert.Empty(t, screens["/login"].Roles, "the login screen is public")
	assert.Equal(t, model.TechError, screens["/reporte"].TechStatus)
	assert.Equal(t, model.TechOK, screens["/clientes"].TechStatus)
	login := model.StateID(screens["/login"].ID, model.StatePage, "fp:Iniciar sesión")
	panel := model.StateID(screens["/panel"].ID, model.StatePage, "fp:Panel")
	var fromLogin int
	for _, tr := range m.Transitions {
		if tr.From == login && tr.To == panel {
			fromLogin++
		}
	}
	assert.Equal(t, 2, fromLogin, "one login transition per role")
	email := model.FieldID(screens["/clientes/nuevo"].ID, "email")
	var kinds []model.RuleKind
	for _, r := range m.Rules {
		if r.Field == email {
			kinds = append(kinds, r.Kind)
		}
	}
	assert.ElementsMatch(t, []model.RuleKind{model.RuleRequired, model.RuleEmail}, kinds)
	for _, a := range m.Actions {
		for _, e := range m.Elements {
			if e.ID == a.Element && e.AccessibleName == "Eliminar" {
				assert.True(t, a.Destructive)
			}
		}
	}
}

// TestEXP_ResultIsDeterministic: two explorations of the same site give the same model.
func TestEXP_ResultIsDeterministic(t *testing.T) {
	a, err := model.Encode(built(t, explored(t, exploretest.DemoSite(), demoInput())))
	require.NoError(t, err)
	b, err := model.Encode(built(t, explored(t, exploretest.DemoSite(), demoInput())))
	require.NoError(t, err)
	assert.Equal(t, string(a), string(b))
}

// TestEXP_AnonymousWithoutRoles: without roles the site is explored as one anonymous visitor.
func TestEXP_AnonymousWithoutRoles(t *testing.T) {
	site := exploretest.DemoSite()
	for p, sp := range site.Pages {
		sp.Public = true
		site.Pages[p] = sp
	}
	site.Landing = "/panel"
	in := demoInput()
	in.Roles = nil
	res := explored(t, site, in)
	require.Len(t, res.Report.Logins, 1)
	assert.Equal(t, explore.AnonymousRole, res.Report.Logins[0].Role)
	assert.Empty(t, site.Submissions())
	assert.True(t, strings.HasPrefix(res.Report.Logins[0].URL, "/"))
	built(t, res)
}

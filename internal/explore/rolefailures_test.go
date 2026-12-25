package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// brokenFor answers a page of error 500 at path to the users whose login is one of the given.
type brokenFor struct {
	*exploretest.Site
	path   string
	logins []string
}

func (s brokenFor) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &brokenTab{Tab: tab, site: s}, err
}

type brokenTab struct {
	explore.Tab
	site  brokenFor
	login string
}

func (t *brokenTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	t.login = fills[0].Value
	return t.Tab.Submit(ctx, fills, submit)
}

func (t *brokenTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	page, err := t.Tab.Visit(ctx, url)
	if !strings.HasSuffix(url, t.site.path) || !strings.Contains(strings.Join(t.site.logins, " "), t.login) {
		return page, err
	}
	return explore.Page{URL: page.URL, Status: 500, Title: "TemplateDoesNotExist", Fingerprint: "fp:500",
		Elements: []explore.Element{exploretest.Button("Local vars", "form.debug"),
			exploretest.Input("Trace", "trace", "text", "form.debug", false),
			exploretest.Input("Buscar", "q", "search", "form.search", false)}}, err
}

// D-21, reading of CA-EXP-05.1: a page that fails for one role and works for another is not "with errors"; the failure
// is of that role, which has no access that works, and what the page of the error shows is not of the system.
func TestEXP05_1_FailureOfOneRole(t *testing.T) {
	explored := func(logins ...string) *explore.Result {
		in := demoInput()
		in.Roles = exploretest.DemoRoles()
		demo := exploretest.DemoSite()
		customers := demo.Pages["/clientes"] // with a field that the page of the error shows too
		customers.Page.Elements = append(customers.Page.Elements,
			exploretest.Input("Buscar", "q", "text", "form.search", false))
		demo.Pages["/clientes"] = customers
		site := brokenFor{demo, "/clientes", logins}
		res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), in)
		require.NoError(t, err)
		return res
	}

	res := explored(exploretest.StaffLogin)
	r := route(t, res.Report, "/clientes")
	assert.Equal(t, explore.StatusFunctional, r.Status)
	assert.Empty(t, r.Problems)
	require.Len(t, r.RoleProblems, 1)
	assert.Equal(t, "staff", r.RoleProblems[0].Role)
	assert.Equal(t, map[string]explore.Access{"staff": explore.AccessError, "admin": explore.AccessAllowed}, r.Access)
	for _, e := range res.Model.Entities.Elements {
		assert.NotEqual(t, "Local vars", e.AccessibleName)
	}
	for _, f := range res.Model.Entities.Fields {
		assert.NotEqual(t, "trace", f.Name)
	}
	b, err := model.NewBuilder()
	require.NoError(t, err)
	m, err := b.Build(context.Background(), res.Model)
	require.NoError(t, err)
	states := map[string]bool{}
	for _, s := range m.States {
		states[s.ID] = true
	}
	for _, ev := range m.Evidence {
		assert.True(t, ev.Kind != model.EvidenceScreenshot || states[ev.Ref], "evidence of a removed state: %s", ev.Ref)
	}
	for _, s := range m.Screens {
		if s.ID == model.ScreenID("/clientes", "GET") {
			assert.Equal(t, model.TechOK, s.TechStatus)
			assert.Equal(t, []string{model.RoleID("admin")}, s.Roles)
			assert.Equal(t, "Clientes", s.Title)
		}
	}

	both := route(t, explored(exploretest.StaffLogin, exploretest.AdminLogin).Report, "/clientes")
	assert.Equal(t, explore.StatusError, both.Status)
	assert.Empty(t, both.RoleProblems)
}

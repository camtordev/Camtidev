package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// HU-EXP-08: the panel that a framework adds by itself is explored after the rest, so its pages do not take the limit
// of states from the pages of the system (django-locallibrary); without a limit it is explored whole.
func TestEXP08_PanelOfTheFrameworkGoesLast(t *testing.T) {
	site := func() *exploretest.Site {
		s := exploretest.DemoSite()
		panel := s.Pages[s.Landing]
		link := exploretest.Link("Panel", "/panel-django/")
		panel.Page.Elements = append([]explore.Element{link}, panel.Page.Elements...)
		s.Pages[s.Landing] = panel
		s.Pages["/panel-django/"] = exploretest.SitePage{Page: explore.Page{Title: "Panel", Fingerprint: "fp:dj",
			Elements: []explore.Element{exploretest.Link("Grupos", "/panel-django/grupos")}}}
		groups := explore.Page{Title: "Grupos", Fingerprint: "fp:gr"}
		s.Pages["/panel-django/grupos"] = exploretest.SitePage{Page: groups}
		return s
	}
	in := demoInput()
	in.Later = []string{"/panel-django"}
	whole := explored(t, site(), in)
	require.Empty(t, whole.Report.Stopped)
	assert.Equal(t, explore.AccessAllowed, route(t, whole.Report, "/panel-django/grupos").Access["admin"])

	in.Limits.MaxStates = whole.Report.States - 1
	cut := explored(t, site(), in)

	assert.Equal(t, explore.StopMaxStates, cut.Report.Stopped)
	for _, v := range cut.Report.PendingVisits {
		assert.Contains(t, v.Route, "/panel-django", "only the panel is left without a visit")
	}
}

// The introspection marks the panel, and only the panel.
func TestAdminPaths(t *testing.T) {
	facts := []analysis.Fact{{Subject: "route:GET /admin/", Predicate: "route", Value: analysis.FrameworkAdmin},
		{Subject: "route:GET /administradores", Predicate: "route", Value: "views.admins"}}
	assert.Equal(t, []string{"/admin"}, analysis.AdminPaths(facts))
}

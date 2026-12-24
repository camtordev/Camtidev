package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// HU-EXP-01: the debug toolbar that a framework adds to every page is not part of the system, neither by its links nor
// by its forms (bluelog, with Flask-DebugToolbar).
func TestEXP01_DevelopmentToolsAreNotScreens(t *testing.T) {
	const link, sent = "/_debug_toolbar/views/sql_select", "/_debug_toolbar/views/sql_explain"
	site := formSite()
	home := site.Pages["/clientes"]
	home.Page.Elements = append(home.Page.Elements, exploretest.Link("SELECT", link))
	site.Pages["/clientes"] = home
	form := site.Pages["/clientes/nuevo"]
	form.Forms = map[string]exploretest.Form{saveSel: {Validate: validateCustomer, Next: sent}}
	site.Pages["/clientes/nuevo"] = form
	for _, p := range []string{link, sent} {
		site.Pages[p] = exploretest.SitePage{Page: explore.Page{Title: "SQL", Fingerprint: "fp:sql"}}
	}

	in := adminInput()
	in.Routes = append(in.Routes, "/_ignition/health-check", "/mini-profiler-resources/results")

	res := explored(t, site, in)

	assert.Zero(t, site.Visits(link))
	for _, r := range res.Report.Routes {
		assert.NotRegexp(t, "_debug_toolbar|_ignition|mini-profiler", r.Route)
	}
	for _, s := range built(t, res).Screens {
		assert.NotContains(t, s.Route, "_debug_toolbar")
	}
}

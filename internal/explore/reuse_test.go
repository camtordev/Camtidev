package explore_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

const layoutSearchSel = "form.search button[type=submit]"

// searchPages are the pages of the demo site with the search box of the layout.
var searchPages = []string{"/panel", "/clientes", "/oculta", "/graficos"}

// layoutSite is the demo site with a search box on several pages, sent to /buscar. query is what the browser says of a
// GET form; it is empty for a form that writes or has no address of its own.
func layoutSite(query string, validate func(map[string]string) map[string]string) *exploretest.Site {
	site := exploretest.DemoSite()
	site.Pages["/buscar"] = exploretest.SitePage{Page: explore.Page{Title: "Resultados", Fingerprint: "fp:buscar"}}
	for _, path := range searchPages {
		sp := site.Pages[path]
		btn := exploretest.Button("Buscar", "form.search")
		btn.Query = query
		box := exploretest.Input("Buscar", "q", "search", "form.search", false)
		sp.Page.Elements = append(sp.Page.Elements, box, btn)
		sp.Forms = map[string]exploretest.Form{layoutSearchSel: {Next: "/buscar", Validate: validate}}
		site.Pages[path] = sp
	}
	return site
}

func searchInput() explore.Input {
	in := adminInput()
	in.Routes = []string{"/oculta"}
	return in
}

// submissions counts the submissions that the site received, by submit button.
func submissions(site *exploretest.Site) map[string]int {
	out := map[string]int{}
	for _, p := range site.Probes() {
		out[p.Submit]++
	}
	return out
}

// learned is what a model says about the forms: its fields with their rules, and the transitions of the forms.
func learned(m *model.Model) (fields, transitions []string) {
	for _, f := range m.Fields {
		fields = append(fields, fmt.Sprint(f.Screen, f.Name, f.DataType, f.Required, f.Rules))
	}
	for _, tr := range m.Transitions {
		transitions = append(transitions, fmt.Sprint(tr.ID, tr.Result))
	}
	return fields, transitions
}

// HU-EXP-03: the search box of a layout is sent four times, not four times per page, and the model knows the same as
// when every page was probed.
func TestEXP03_SameQueryOnManyPagesIsSentOnce(t *testing.T) {
	apart, shared := layoutSite("", nil), layoutSite(`["http://demo.test/buscar",[]]`, nil)

	all := explored(t, apart, searchInput())
	once := explored(t, shared, searchInput())

	assert.Equal(t, 4*len(searchPages), submissions(apart)[layoutSearchSel])
	assert.Equal(t, 4, submissions(shared)[layoutSearchSel])
	wantFields, wantTransitions := learned(built(t, all))
	fields, transitions := learned(built(t, once))
	assert.Equal(t, wantFields, fields)
	assert.Equal(t, wantTransitions, transitions)
	require.Len(t, once.Report.ReusedForms, len(searchPages)-1)
	assert.Equal(t, []string{"empty", "invalid", "boundary", "valid"}, once.Report.ReusedForms[0].Kinds)
	assert.Empty(t, all.Report.ReusedForms)
}

// HU-EXP-03: when the page of the form shows the answer, each page may show its own, so every one is probed.
func TestEXP03_QueryAnsweredOnItsPageIsSentOnEach(t *testing.T) {
	site := layoutSite(`["http://demo.test/buscar",[]]`, func(v map[string]string) map[string]string {
		if v["#f-q"] == "" {
			return map[string]string{"#f-q": "Escribe qué buscar."}
		}
		return nil
	})

	res := explored(t, site, searchInput())

	assert.Equal(t, 4*len(searchPages), submissions(site)[layoutSearchSel])
	assert.Empty(t, res.Report.ReusedForms)
}

// HU-EXP-03: the second role that gets the same answer to the empty form of a page sends only the valid values: that
// it may use the form is its own fact, and the rules of the fields are already proved.
func TestEXP03_SecondRoleSendsHalfOfTheForm(t *testing.T) {
	alone, both := formSite(), formSite()
	one := built(t, explored(t, alone, adminInput()))
	res := explored(t, both, demoInput())
	two := built(t, res)

	assert.Equal(t, 8, submissions(alone)[saveSel], "two forms")
	assert.Equal(t, 12, submissions(both)[saveSel], "4 of the first role and 2 of the second, by form")
	var kinds []string
	for _, p := range probesOf(res.Report, "/clientes/nuevo") {
		kinds = append(kinds, p.Role+" "+p.Kind)
	}
	assert.Equal(t, []string{"admin empty", "admin invalid", "admin boundary", "admin valid", "staff empty",
		"staff valid"}, kinds)
	wantFields, _ := learned(one)
	fields, _ := learned(two)
	assert.Equal(t, wantFields, fields)
	last := probesOf(res.Report, "/clientes/nuevo")[5]
	assert.True(t, slices.ContainsFunc(two.Transitions, func(tr model.Transition) bool {
		return tr.Role == model.RoleID("staff") && tr.To == last.State && tr.Result == model.ResultSuccess
	}), "the second role is known to be able to use the form")
	require.Len(t, res.Report.ReusedForms, 2)
	assert.Equal(t, []string{"invalid", "boundary"}, res.Report.ReusedForms[0].Kinds)
}

// HU-EXP-03: a role that gets another answer is probed in full.
func TestEXP03_AnotherAnswerIsProbedInFull(t *testing.T) {
	site := formSite()
	sent := 0
	validate := func(v map[string]string) map[string]string {
		if sent++; sent > 4 { // the submissions of the second role
			return map[string]string{nameSel: "No tienes permiso."}
		}
		return validateCustomer(v)
	}
	sp := site.Pages["/clientes/nuevo"]
	sp.Forms = map[string]exploretest.Form{saveSel: {Next: "/clientes", Validate: validate}}
	site.Pages["/clientes/nuevo"] = sp

	res := explored(t, site, demoInput())

	assert.Len(t, probesOf(res.Report, "/clientes/nuevo"), 8)
}

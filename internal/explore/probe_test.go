package explore_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
)

const (
	takenEmail = "lucia@example.com"
	nameSel    = "#f-name"
	emailSel   = "#f-correo"
	saveSel    = "form.customer button[type=submit]"
)

// validateCustomer is the server validation of the customer form of formSite.
func validateCustomer(v map[string]string) map[string]string {
	errs := map[string]string{}
	switch name := v[nameSel]; {
	case name == "":
		errs[nameSel] = "El nombre es obligatorio."
	case len(name) > 80:
		errs[nameSel] = "El nombre no puede superar 80 caracteres."
	}
	switch email := v[emailSel]; {
	case email == "":
		errs[emailSel] = "El correo es obligatorio."
	case !strings.Contains(email, "@"):
		errs[emailSel] = "El correo no es válido."
	case email == takenEmail:
		errs[emailSel] = "El correo ya está registrado."
	}
	return errs
}

// formSite is the demo site with a customer form that the server validates: a required name of at
// most 80 characters and a required, valid and unique email. The list of customers shows the email
// of a customer.
func formSite() *exploretest.Site {
	site := exploretest.DemoSite()
	sp := site.Pages["/clientes/nuevo"]
	sp.Page.Lang = "es-BO"
	sp.Page.Elements = append(sp.Page.Elements, exploretest.Input("Correo", "correo", "email", "form.customer", true))
	sp.Forms = map[string]exploretest.Form{saveSel: {Validate: validateCustomer, Next: "/clientes"}}
	site.Pages["/clientes/nuevo"] = sp
	edit := sp
	edit.Forms = map[string]exploretest.Form{saveSel: {Validate: validateCustomer, Next: "/clientes/1"}}
	site.Pages["/clientes/1/editar"] = edit
	list := site.Pages["/clientes"]
	list.Page.Text = append(list.Page.Text, "Lucía García · "+takenEmail)
	site.Pages["/clientes"] = list
	return site
}

func probesOf(rep explore.Report, route string) []explore.ProbeRecord {
	var out []explore.ProbeRecord
	for _, p := range rep.Probes {
		if p.Route == route {
			out = append(out, p)
		}
	}
	return out
}

// TestEXP03_1_FourSubmissionsPerForm (T-EXP-03.1, U part): each form is sent empty, with invalid
// values, with values past its limits and with valid values, reloading it before each one.
func TestEXP03_1_FourSubmissionsPerForm(t *testing.T) {
	site := formSite()
	res := explored(t, site, adminInput())
	for _, route := range []string{"/clientes/nuevo", "/clientes/{id}/editar"} {
		got := probesOf(res.Report, route)
		require.Len(t, got, 4, route)
		kinds := []string{got[0].Kind, got[1].Kind, got[2].Kind, got[3].Kind}
		assert.Equal(t, []string{"empty", "invalid", "boundary", "valid"}, kinds, route)
		assert.False(t, got[0].Accepted)
		assert.True(t, got[3].Accepted, "valid values are accepted")
	}
	probes := site.Probes()
	require.Len(t, probes, 8)
	first := probes[0]
	assert.Equal(t, "/clientes/nuevo", first.Path)
	for _, f := range first.Fills {
		assert.Empty(t, f.Value)
	}
	assert.Equal(t, "no-es-un-correo", fillOf(probes[1], emailSel))
	assert.Equal(t, takenEmail, fillOf(probes[2], emailSel), "the boundary probe reuses an email the app shows")
	assert.Len(t, fillOf(probes[2], nameSel), 81)
}

func fillOf(p exploretest.Probe, sel string) string {
	for _, f := range p.Fills {
		if f.Selector == sel {
			return f.Value
		}
	}
	return ""
}

// TestEXP03_2_MessagesOnTheirFields (T-EXP-03.2, U part): the messages of required, email and
// unique are associated to their field and kept on the rule with the language of the page, with
// the screenshot of the error state and the response of the server as evidence.
func TestEXP03_2_MessagesOnTheirFields(t *testing.T) {
	res := explored(t, formSite(), adminInput())
	m := built(t, res)
	screen := model.ScreenID("/clientes/nuevo", "GET")
	email := model.FieldID(screen, "correo")
	name := model.FieldID(screen, "name")
	want := map[string]map[model.RuleKind]string{
		email: {model.RuleRequired: "El correo es obligatorio.", model.RuleEmail: "El correo no es válido.",
			model.RuleUnique: "El correo ya está registrado."},
		name: {model.RuleRequired: "El nombre es obligatorio.",
			model.RuleMaxLength: "El nombre no puede superar 80 caracteres."},
	}
	for field, rules := range want {
		for kind, text := range rules {
			r := ruleOf(t, m, field, kind)
			assert.Equal(t, text, r.Messages["es"], "%s %s", field, kind)
			assert.True(t, hasEvidence(m, r, model.EvidenceScreenshot), "%s %s screenshot", field, kind)
			assert.True(t, hasEvidence(m, r, model.EvidenceNetwork), "%s %s response", field, kind)
		}
	}
	for _, p := range probesOf(res.Report, "/clientes/nuevo")[:3] {
		st, ok := stateByID(m, p.State)
		require.True(t, ok, p.State)
		assert.Equal(t, screen, st.Screen, "error states belong to the form screen")
		assert.NotEmpty(t, p.Messages)
	}
}

func ruleOf(t *testing.T, m *model.Model, field string, kind model.RuleKind) model.Rule {
	t.Helper()
	for _, r := range m.Rules {
		if r.Field == field && r.Kind == kind {
			return r
		}
	}
	t.Fatalf("no %s rule on %s", kind, field)
	return model.Rule{}
}

func hasEvidence(m *model.Model, r model.Rule, kind model.EvidenceKind) bool {
	facts := map[string]bool{}
	for _, f := range r.Facts {
		facts[f] = true
	}
	for _, f := range m.Facts {
		if !facts[f.ID] {
			continue
		}
		for _, id := range f.Evidence {
			for _, ev := range m.Evidence {
				if ev.ID == id && ev.Kind == kind {
					return true
				}
			}
		}
	}
	return false
}

func stateByID(m *model.Model, id string) (model.State, bool) {
	for _, s := range m.States {
		if s.ID == id {
			return s, true
		}
	}
	return model.State{}, false
}

// TestEXP03_3_ProbeContradictsAnalysis (T-EXP-03.3, U part): a rule of the code that the probe
// confirms rises in confidence; one it contradicts becomes a discrepancy of the model.
func TestEXP03_3_ProbeContradictsAnalysis(t *testing.T) {
	res := explored(t, formSite(), adminInput())
	name := model.FieldID(model.ScreenID("/clientes/nuevo", "GET"), "name")
	static := []model.Evidence{{Kind: model.EvidenceCode, Ref: "app/Http/Requests/ClienteRequest.php:12",
		Hash: "sha256:" + strings.Repeat("0", 64)}}
	res.Model.Claims = append(res.Model.Claims,
		model.Claim{Subject: name, Predicate: "rule:maxLength", Value: "100", Origin: model.OriginStatic,
			Evidence: static},
		model.Claim{Subject: name, Predicate: "rule:required", Value: "", Origin: model.OriginStatic,
			Evidence: static})
	m := built(t, res)
	maxFacts := map[string]bool{}
	for _, f := range m.Facts {
		if f.Subject == name && f.Predicate == "rule:maxLength" {
			maxFacts[f.ID] = true
		}
	}
	var found bool
	for _, d := range m.Discrepancies {
		for _, f := range d.Facts {
			found = found || maxFacts[f]
		}
	}
	assert.True(t, found, "maxLength 100 in the code and 80 in the app is a discrepancy")
	required := ruleOf(t, m, name, model.RuleRequired)
	for _, f := range m.Facts {
		if f.Subject == name && f.Predicate == "rule:required" {
			assert.Equal(t, model.ConfidenceHigh, f.Confidence)
		}
	}
	assert.NotEmpty(t, required.Facts)
}

// fakeLLM answers form fills; fail lists the tiers whose next call fails.
type fakeLLM struct {
	mu     sync.Mutex
	calls  []llm.Tier
	fail   map[llm.Tier]int
	budget int
	answer string
}

func (f *fakeLLM) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.budget > 0 && len(f.calls) >= f.budget {
		return llm.Response{}, &llm.BudgetError{Stage: req.Stage, Scope: llm.BudgetScopeStage}
	}
	f.calls = append(f.calls, req.Tier)
	if f.fail[req.Tier] > 0 {
		f.fail[req.Tier]--
		return llm.Response{}, errors.New("fake: invalid answer")
	}
	return llm.Response{JSON: []byte(f.answer)}, nil
}

func (f *fakeLLM) tiers() []llm.Tier {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]llm.Tier(nil), f.calls...)
}

func exploredWith(t *testing.T, site *exploretest.Site, g llm.Gateway) *explore.Result {
	t.Helper()
	res, err := explore.New(explore.Deps{Browser: site, LLM: g}).Explore(context.Background(), adminInput())
	require.NoError(t, err)
	return res
}

const goodAnswer = `{"name": "Rosa Quispe", "correo": "rosa.quispe@example.com"}`

// TestEXP07_1_NoFormsNoLLM (T-EXP-07.1, U part): links, tabs, menus and dialogs never call the
// model: a site without forms makes 0 calls.
func TestEXP07_1_NoFormsNoLLM(t *testing.T) {
	site := statesSite()
	for path, sp := range site.Pages {
		sp.Page.Elements = slices.DeleteFunc(slices.Clone(sp.Page.Elements),
			func(e explore.Element) bool { return e.Form == "form.customer" })
		site.Pages[path] = sp
	}
	g := &fakeLLM{answer: goodAnswer}
	res := exploredWith(t, site, g)
	assert.Empty(t, res.Report.Probes)
	assert.NotEmpty(t, res.Report.States)
	assert.Empty(t, g.tiers())
	assert.Empty(t, res.Report.LLMCalls)
}

// TestEXP07_2_StrongOnlyWhenFastFails (T-EXP-07.2, U part): forms are filled by the fast model; a
// failed fast call is repeated once by the strong model.
func TestEXP07_2_StrongOnlyWhenFastFails(t *testing.T) {
	g := &fakeLLM{answer: goodAnswer, fail: map[llm.Tier]int{llm.TierFast: 1}}
	res := exploredWith(t, formSite(), g)
	assert.Equal(t, []llm.Tier{llm.TierFast, llm.TierStrong, llm.TierFast}, g.tiers())
	require.Len(t, res.Report.LLMCalls, 3)
	assert.True(t, res.Report.LLMCalls[0].Failed)
	assert.Equal(t, llm.TierStrong, res.Report.LLMCalls[1].Tier)
	valid := probesOf(res.Report, "/clientes/nuevo")[3]
	assert.Equal(t, llm.TierStrong, valid.Tier)
	assert.True(t, valid.Accepted)
}

// TestEXP07_2_StrongWhenFastValuesRejected: when the server rejects the valid values of the fast
// model, the strong model fills the form once more.
func TestEXP07_2_StrongWhenFastValuesRejected(t *testing.T) {
	g := &fakeLLM{answer: `{"name": "Rosa Quispe", "correo": "` + takenEmail + `"}`}
	res := exploredWith(t, formSite(), g)
	got := probesOf(res.Report, "/clientes/nuevo")
	require.Len(t, got, 5)
	assert.Equal(t, "valid", got[4].Kind)
	assert.Equal(t, llm.TierStrong, got[4].Tier)
	assert.Contains(t, g.tiers(), llm.TierStrong)
}

// TestEXP07_3_BudgetStopsWithPendingForms (T-EXP-07.3, U part): with a budget of one call the run
// stops and reports the forms left without probes.
func TestEXP07_3_BudgetStopsWithPendingForms(t *testing.T) {
	g := &fakeLLM{answer: goodAnswer, budget: 1}
	res := exploredWith(t, formSite(), g)
	assert.Equal(t, explore.StopBudget, res.Report.Stopped)
	require.NotEmpty(t, res.Report.PendingForms)
	assert.Equal(t, saveSel, res.Report.PendingForms[0].Form)
	assert.Len(t, g.tiers(), 1)
	assert.Equal(t, res.Report.PendingForms, res.Report.PendingList().Forms)
}

// TestEXP03_ProbesAreDeterministic: two runs over the same site make the same probes.
func TestEXP03_ProbesAreDeterministic(t *testing.T) {
	a := explored(t, formSite(), adminInput())
	b := explored(t, formSite(), adminInput())
	assert.Equal(t, a.Report.Probes, b.Report.Probes)
	assert.Equal(t, a.Model, b.Model)
}

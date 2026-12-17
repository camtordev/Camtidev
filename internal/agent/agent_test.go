package agent_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
)

// F-LAR IDs from testdata/fixtures/f-lar/README.md.
const (
	stateDashboard = "stt_a16469695fc0"
	stateCreated   = "stt_bf6e6f1ca65c"
	screenCreate   = "scr_57e0820d9932"
	fieldEmail     = "fld_a18eb34fd1d9"
	ruleEmailReq   = "rul_1b78bd6c90a2"
	ruleEmailUniq  = "rul_39b86dced1aa"
)

func TestAGE01_1_GuideStepsAreTheGraphPath(t *testing.T) {
	f := newFixture(t, nil, "staff")
	q := agent.Question{Text: "¿Cómo creo un cliente?", Path: "/dashboard"}
	f.reply(q, out{Kind: "guide", Target: stateCreated,
		Claims: []claimOut{{Text: "Se crea desde «Nuevo cliente».", Refs: []string{screenCreate}}}})
	ans := f.answer(q)
	require.Equal(t, agent.KindGuide, ans.Kind)

	path, err := model.NewQuery(f.m).ShortestPath(stateDashboard, stateCreated, modeltest.RoleID(t, f.m, "staff"))
	require.NoError(t, err)
	require.Len(t, ans.Steps, len(path.Steps))
	for i, s := range path.Steps {
		assert.Equal(t, s.Element, ans.Steps[i].Element, "step %d", i)
		assert.Equal(t, s.ElementName, ans.Steps[i].Name, "step %d", i)
	}
	assert.Equal(t, []string{"Clientes", "Nuevo cliente", "Guardar"},
		[]string{ans.Steps[0].Name, ans.Steps[1].Name, ans.Steps[2].Name})
	assert.Equal(t, "agent.step.navigate|Clientes", ans.Steps[0].Text)
	assert.Equal(t, "agent.step.submit|Guardar", ans.Steps[2].Text)
	assert.Equal(t, "/customers/create", ans.Steps[2].Route)
}

func TestAGE01_2_EveryStepHighlightsAModelElement(t *testing.T) {
	f := newFixture(t, nil, "admin")
	q := agent.Question{Text: "¿Cómo creo un cliente?", Path: "/dashboard"}
	f.reply(q, out{Kind: "guide", Target: screenCreate,
		Claims: []claimOut{{Text: "Abre el formulario de cliente.", Refs: []string{screenCreate}}}})
	ans := f.answer(q)
	require.Len(t, ans.Steps, 2)
	elements := map[string]model.Element{}
	for _, e := range f.m.Elements {
		elements[e.ID] = e
	}
	for _, s := range ans.Steps {
		e, ok := elements[s.Element]
		require.True(t, ok, "element %s in the model", s.Element)
		assert.Equal(t, e.AccessibleName, s.Name)
		require.NotEmpty(t, s.Locators)
		assert.Equal(t, "role", s.Locators[0].Strategy, "locators by priority")
	}
}

func TestAGE01_GuideWithoutRouteOrCurrentScreen(t *testing.T) {
	m := modeltest.Hide(t, modeltest.FLAR(t), "/customers/create")
	f := newFixture(t, m, "staff")
	q := agent.Question{Text: "¿Cómo creo un cliente?", Path: "/dashboard"}
	f.reply(q, out{Kind: "guide", Target: stateCreated, Claims: []claimOut{{Text: "x", Refs: []string{stateCreated}}}})
	assert.Equal(t, agent.KindNoRoute, f.answer(q).Kind)

	f = newFixture(t, nil, "staff")
	q = agent.Question{Text: "¿Cómo creo un cliente?", Path: "/no-existe"}
	f.reply(q, out{Kind: "guide", Target: stateCreated, Claims: []claimOut{{Text: "x", Refs: []string{stateCreated}}}})
	ans := f.answer(q)
	assert.Equal(t, agent.KindNoRoute, ans.Kind)
	assert.Equal(t, "agent.guide.no_current", ans.Text)
}

func TestAGE03_1_FieldDataHasRequiredRulesAndMessages(t *testing.T) {
	f := newFixture(t, nil, "staff")
	q := agent.Question{Text: "¿Qué pide el campo correo?", Path: "/customers/create"}
	req := f.reply(q, out{Kind: "explain", Claims: []claimOut{
		{Text: "Es obligatorio: «El campo correo electrónico es obligatorio.»",
			Refs: []string{fieldEmail, ruleEmailReq}},
		{Text: "Debe ser único.", Refs: []string{ruleEmailUniq}},
	}})
	data := appData(t, req)
	screen := data["current_screen"].(map[string]any)
	var email map[string]any
	for _, fd := range screen["fields"].([]any) {
		if fd.(map[string]any)["id"] == fieldEmail {
			email = fd.(map[string]any)
		}
	}
	require.NotNil(t, email)
	assert.Equal(t, true, email["required"])
	kinds := map[string]string{}
	for _, r := range email["rules"].([]any) {
		rule := r.(map[string]any)
		msg, _ := rule["messages"].(map[string]any)["es"].(string)
		kinds[rule["kind"].(string)] = msg
	}
	assert.Equal(t, "El campo correo electrónico es obligatorio.", kinds["required"])
	assert.Contains(t, kinds, "email")
	assert.Equal(t, "El valor del campo correo electrónico ya está en uso.", kinds["unique"])

	ans := f.answer(q)
	assert.Equal(t, agent.KindExplain, ans.Kind)
	assert.Contains(t, ans.Text, "El campo correo electrónico es obligatorio.")
	assert.ElementsMatch(t, []string{fieldEmail, ruleEmailReq, ruleEmailUniq}, ans.Refs)
}

func TestAGE03_2_SelectionResolvesToTheField(t *testing.T) {
	f := newFixture(t, nil, "staff")
	q := agent.Question{Text: "¿Qué es esto?", Path: "/customers/create",
		Selection: &agent.Selection{Role: "textbox", Name: "Correo electrónico", Field: "email"}}
	req := f.reply(q, out{Kind: "unknown"})
	sel := appData(t, req)["selected"].(map[string]any)
	assert.Equal(t, "elm_fd5097da344d", sel["id"])
	assert.Equal(t, fieldEmail, sel["field"].(map[string]any)["id"])

	q.Selection = &agent.Selection{Role: "textbox", Name: "Nombre"}
	req = f.reply(q, out{Kind: "unknown"})
	assert.Equal(t, "elm_99e909213135", appData(t, req)["selected"].(map[string]any)["id"])
}

func TestAGE03_3_ScreenDescriptionIncludesDevEdits(t *testing.T) {
	m := modeltest.FLAR(t)
	for i := range m.Screens {
		if m.Screens[i].ID == screenCreate {
			m.Screens[i].Descriptions["es"] = "Alta de clientes nuevos (texto editado por el dev)."
			m.Screens[i].Visibility = model.VisibilityWarning
			m.Screens[i].DevMessage = map[string]string{"es": "El guardado tarda unos segundos."}
		}
	}
	f := newFixture(t, m, "staff")
	q := agent.Question{Text: "¿Para qué sirve esta pantalla?", Path: "/customers/create"}
	req := f.reply(q, out{Kind: "explain"})
	screen := appData(t, req)["current_screen"].(map[string]any)
	assert.Equal(t, "Alta de clientes nuevos (texto editado por el dev).", screen["description"])
	assert.Equal(t, "El guardado tarda unos segundos.", screen["dev_message"])
	assert.Equal(t, "warning", screen["visibility"])
}

// T-REV-04.1 (agent side): the message of the dev on an action reaches the data of the agent.
func TestREV04_1_ActionMessageReachesTheAgent(t *testing.T) {
	m := modeltest.FLAR(t)
	for i := range m.Actions {
		m.Actions[i].DevMessage = map[string]string{"es": "Esta acción no envía correos en la demo."}
	}
	f := newFixture(t, m, "staff")
	q := agent.Question{Text: "¿Qué hace el botón guardar?", Path: "/customers/create"}
	req := f.reply(q, out{Kind: "explain"})
	elements := appData(t, req)["current_screen"].(map[string]any)["elements"].([]any)
	found := false
	for _, e := range elements {
		found = found || e.(map[string]any)["dev_message"] == "Esta acción no envía correos en la demo."
	}
	assert.True(t, found, "some element of the screen carries the message of its action")
}

func TestAGE04_1_ClaimWithoutReferenceIsReplacedByAbstention(t *testing.T) {
	cases := []struct {
		name   string
		claims []claimOut
	}{
		{"no refs", []claimOut{{Text: "El correo es obligatorio.", Refs: []string{fieldEmail}},
			{Text: "Y se exporta a Excel."}}},
		{"unknown ref", []claimOut{{Text: "Se exporta a Excel.", Refs: []string{"scr_000000000000"}}}},
		{"no claims", nil},
	}
	for _, tc := range cases {
		t.Run("T-AGE-04.1 "+tc.name, func(t *testing.T) {
			f := newFixture(t, nil, "staff")
			q := agent.Question{Text: "¿Qué pide el campo correo?", Path: "/customers/create"}
			f.reply(q, out{Kind: "explain", Claims: tc.claims})
			ans := f.answer(q)
			assert.Equal(t, agent.KindUnknown, ans.Kind)
			assert.Equal(t, "agent.unknown", ans.Text, "the whole answer is replaced")
			assert.Empty(t, ans.Steps)
		})
	}
}

func TestAGE04_1_HiddenScreenIsNotAValidReference(t *testing.T) {
	m := modeltest.Hide(t, modeltest.FLAR(t), "/users")
	f := newFixture(t, m, "admin")
	q := agent.Question{Text: "¿Qué hay en usuarios?", Path: "/dashboard"}
	f.reply(q, out{Kind: "explain", Claims: []claimOut{{Text: "Lista usuarios.",
		Refs: []string{modeltest.ScreenID(t, m, "/users")}}}})
	assert.Equal(t, agent.KindUnknown, f.answer(q).Kind)
}

func TestAGE04_2_NoEvidenceSaysItDoesNotKnow(t *testing.T) {
	f := newFixture(t, nil, "staff")
	q := agent.Question{Text: "¿Cómo exporto a Excel?", Path: "/customers"}
	req := f.reply(q, out{Kind: "unknown"})
	assert.Nil(t, appData(t, req)["matches"], "no feature of the model matches")
	ans := f.answer(q)
	assert.Equal(t, agent.KindUnknown, ans.Kind)
	assert.Equal(t, "agent.unknown", ans.Text)
}

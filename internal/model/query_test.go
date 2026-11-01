package model_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

func transitionsOf(p model.Path) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Transition)
	}
	return out
}

// T-MOD-04.1 (CA-MOD-04.1): from "inicio" to "cliente creado" the shortest path is the sequence
// verified by hand in testdata/fixtures/f-lar/README.md.
func TestMOD04_1_ShortestPathFLAR(t *testing.T) {
	m := modeltest.FLAR(t)
	q := model.NewQuery(m)
	from, to := modeltest.StateID(t, m, "inicio"), modeltest.StateID(t, m, "cliente creado")

	p, err := q.ShortestPath(from, to, modeltest.RoleID(t, m, "staff"))
	require.NoError(t, err)
	assert.Equal(t, []string{"trn_e59703d017c5", "trn_b87b03ae9708", "trn_3a0209e1a376"}, transitionsOf(p))
	assert.Equal(t, []string{"Clientes", "Nuevo cliente", "Guardar"},
		[]string{p.Steps[0].ElementName, p.Steps[1].ElementName, p.Steps[2].ElementName})
	assert.Equal(t, model.ActionSubmit, p.Steps[2].ActionKind)
	assert.Equal(t, "act_f97c354e69b5", p.Steps[2].Action)

	p, err = q.ShortestPath(from, to, modeltest.RoleID(t, m, "admin"))
	require.NoError(t, err)
	assert.Equal(t, []string{"trn_10349e04ac9a", "trn_d690219251fe", "trn_f573ad9bb039"}, transitionsOf(p))
}

// CA-MOD-04.1: a role without valid actions gets "no path"; same state is an empty path.
func TestMOD04_1_NoPathForRole(t *testing.T) {
	m := modeltest.FLAR(t)
	q := model.NewQuery(m)
	inicio, users := modeltest.StateID(t, m, "inicio"), modeltest.StateID(t, m, "usuarios")

	_, err := q.ShortestPath(inicio, users, modeltest.RoleID(t, m, "staff"))
	assert.ErrorIs(t, err, model.ErrNoPath)
	p, err := q.ShortestPath(inicio, users, modeltest.RoleID(t, m, "admin"))
	require.NoError(t, err)
	assert.Equal(t, []string{"trn_8f66097afee2"}, transitionsOf(p))

	p, err = q.ShortestPath(inicio, inicio, modeltest.RoleID(t, m, "staff"))
	require.NoError(t, err)
	assert.Empty(t, p.Steps)
	_, err = q.ShortestPath(inicio, users, "rol_000000000000")
	assert.ErrorIs(t, err, model.ErrNotFound)
	_, err = q.ShortestPath(inicio, "stt_000000000000", modeltest.RoleID(t, m, "staff"))
	assert.ErrorIs(t, err, model.ErrNotFound)
}

// T-MOD-04.2 (CA-MOD-04.2): the email field of the customer form has required, email and unique,
// each with its evidence and observed message.
func TestMOD04_2_FieldDetailEmail(t *testing.T) {
	m := modeltest.FLAR(t)
	q := model.NewQuery(m)
	d, err := q.FieldDetail(model.FieldID(modeltest.ScreenID(t, m, "/customers/create"), "email"))
	require.NoError(t, err)

	assert.Equal(t, "email", d.Name)
	assert.Equal(t, "email", d.Type.Value)
	assert.NotEmpty(t, d.Type.Evidence)
	assert.Equal(t, "true", d.Required.Value)
	assert.NotEmpty(t, d.Required.Evidence)
	kinds := map[model.RuleKind]model.RuleDetail{}
	for _, r := range d.Rules {
		kinds[r.Kind] = r
		assert.NotEmpty(t, r.Evidence, r.Kind)
		require.Len(t, r.Messages, 1, r.Kind)
		assert.Equal(t, "es", r.Messages[0].Lang)
		assert.NotEmpty(t, r.Messages[0].Text)
		assert.NotEmpty(t, r.Messages[0].Evidence, r.Kind)
	}
	require.Len(t, kinds, 3)
	assert.Contains(t, kinds, model.RuleRequired)
	assert.Contains(t, kinds, model.RuleEmail)
	assert.Equal(t, []string{"customers", "email"}, kinds[model.RuleUnique].Params)
	assert.Equal(t, "El valor del campo correo electrónico ya está en uso.", kinds[model.RuleUnique].Messages[0].Text)
	var evKinds []model.EvidenceKind
	for _, ev := range kinds[model.RuleUnique].Evidence {
		evKinds = append(evKinds, ev.Kind)
	}
	assert.ElementsMatch(t, []model.EvidenceKind{model.EvidenceCode, model.EvidenceNetwork}, evKinds)
}

// CA-MOD-04.2: a fact that lost a reconciliation is never cited.
func TestMOD04_2_FieldDetailCitesCurrentFactsOnly(t *testing.T) {
	m := modeltest.FLAR(t)
	d, err := model.NewQuery(m).FieldDetail(model.FieldID(modeltest.ScreenID(t, m, "/customers/create"), "name"))
	require.NoError(t, err)
	for _, r := range d.Rules {
		if r.Kind != model.RuleMaxLength {
			continue
		}
		assert.Equal(t, []string{"100"}, r.Params)
		for _, ev := range r.Evidence {
			assert.NotEqual(t, "app/Http/Requests/StoreCustomerRequest.php:12", ev.Ref,
				"the static fact of 255 lost and is not cited")
		}
		return
	}
	t.Fatal("no maxLength rule")
}

// T-MOD-04.3 (CA-MOD-04.3): hiding an intermediate screen gives the alternative route, or no route
// when there is none; hidden screens are not in any answer.
func TestMOD04_3_HiddenScreensAvoided(t *testing.T) {
	m := modeltest.FLAR(t)
	staff := modeltest.RoleID(t, m, "staff")
	from, to := modeltest.StateID(t, m, "inicio"), modeltest.StateID(t, m, "cliente creado")

	p, err := model.NewQuery(modeltest.Hide(t, m, "/customers")).ShortestPath(from, to, staff)
	require.NoError(t, err)
	assert.Equal(t, []string{"trn_cb788ae06a49", "trn_ed30ba6bddc9", "trn_0effd05bc688", "trn_3a0209e1a376"},
		transitionsOf(p))

	hidden := modeltest.Hide(t, m, "/customers/create")
	q := model.NewQuery(hidden)
	_, err = q.ShortestPath(from, to, staff)
	assert.ErrorIs(t, err, model.ErrNoPath)

	create := modeltest.ScreenID(t, m, "/customers/create")
	_, err = q.FieldDetail(model.FieldID(create, "email"))
	assert.ErrorIs(t, err, model.ErrNotFound)
	st, err := q.ScreenStatus(create)
	require.NoError(t, err)
	assert.Equal(t, model.ScreenStatus{ID: create, Visibility: model.VisibilityHidden}, st)
	for _, f := range q.SearchFeatures("nuevo cliente", staff, "es") {
		assert.NotEqual(t, create, f.ID)
		assert.NotEqual(t, model.FeatureFlow, f.Kind, "the flow crosses the hidden screen")
	}
}

// T-MOD-04.4 (CA-MOD-04.4): the same query repeated 100 times gives 100 identical results.
func TestMOD04_4_QueriesAreDeterministic(t *testing.T) {
	m := modeltest.FLAR(t)
	staff := modeltest.RoleID(t, m, "staff")
	from, to := modeltest.StateID(t, m, "inicio"), modeltest.StateID(t, m, "cliente creado")
	field := model.FieldID(modeltest.ScreenID(t, m, "/customers/create"), "email")
	run := func() string {
		q := model.NewQuery(m)
		p, err := q.ShortestPath(from, to, staff)
		require.NoError(t, err)
		d, err := q.FieldDetail(field)
		require.NoError(t, err)
		return fmt.Sprintf("%+v|%+v|%+v", p, d, q.SearchFeatures("cliente", staff, "es"))
	}
	want := run()
	for i := range 100 {
		assert.Equal(t, want, run(), "repetition %d", i)
	}
}

// Search by text, role and language; screen status; element locators by priority.
func TestMOD04_SearchStatusAndLocators(t *testing.T) {
	m := modeltest.FLAR(t)
	q := model.NewQuery(m)
	staff, admin := modeltest.RoleID(t, m, "staff"), modeltest.RoleID(t, m, "admin")
	users := modeltest.ScreenID(t, m, "/users")

	found := q.SearchFeatures("Crear cliente", staff, "es")
	require.NotEmpty(t, found)
	assert.Equal(t, model.FeatureFlow, found[0].Kind, "the flow goal matches both words")
	assert.Equal(t, 2, found[0].Score)
	assert.Empty(t, q.SearchFeatures("administración", staff, "es"), "users is admin only")
	adminFound := q.SearchFeatures("administracion", admin, "es")
	require.Len(t, adminFound, 1, "accents are ignored")
	assert.Equal(t, users, adminFound[0].ID)
	assert.NotEmpty(t, q.SearchFeatures("customer", staff, "en"))
	assert.Nil(t, q.SearchFeatures("  ", staff, "es"))

	st, err := q.ScreenStatus(users)
	require.NoError(t, err)
	assert.Equal(t, model.VisibilityVisible, st.Visibility)
	assert.Equal(t, []string{admin}, st.Roles)
	_, err = q.ScreenStatus("scr_000000000000")
	assert.ErrorIs(t, err, model.ErrNotFound)

	email := model.ElementID(modeltest.StateID(t, m, "formulario de cliente"), "textbox", "Correo electrónico", 0)
	locs, err := q.ElementLocators(email)
	require.NoError(t, err)
	assert.Equal(t, []string{"role", "label", "css"}, []string{locs[0].Strategy, locs[1].Strategy, locs[2].Strategy})
	_, err = model.NewQuery(modeltest.Hide(t, m, "/customers/create")).ElementLocators(email)
	assert.ErrorIs(t, err, model.ErrNotFound)
}

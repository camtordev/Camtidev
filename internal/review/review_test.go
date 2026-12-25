package review_test

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/review"
)

func applier() review.Applier { return review.Applier{Lang: "es"} }

func screenOf(t *testing.T, m model.Model, id string) model.Screen {
	t.Helper()
	for _, s := range m.Screens {
		if s.ID == id {
			return s
		}
	}
	require.Failf(t, "missing screen", "%s is not in the published model", id)
	return model.Screen{}
}

// T-REV-01.1 (CA-REV-01.1): a screen marked "in development" is published that way.
func TestREV01_1_VisibilityReachesThePublishedModel(t *testing.T) {
	m := modeltest.FLAR(t)
	id := modeltest.ScreenID(t, m, "/customers/create")
	d := review.New()
	require.NoError(t, d.SetVisibility(id, model.VisibilityInDevelopment))

	pub, rep, err := applier().Apply(*m, d)
	require.NoError(t, err)
	assert.Equal(t, model.VisibilityInDevelopment, screenOf(t, pub, id).Visibility)
	assert.Empty(t, rep.Hidden)
	assert.Equal(t, model.VisibilityVisible, screenOf(t, *m, id).Visibility, "the input model is not changed")
}

// CA-REV-01.2: a screen with errors and no decision is hidden; a decision of the dev wins.
func TestREV01_2_ErrorScreenHiddenByDefault(t *testing.T) {
	m := modeltest.FLAR(t)
	id := modeltest.ScreenID(t, m, "/users")
	for i := range m.Screens {
		if m.Screens[i].ID == id {
			m.Screens[i].TechStatus = model.TechError
		}
	}
	pub, rep, err := applier().Apply(*m, review.New())
	require.NoError(t, err)
	assert.Equal(t, []string{id}, rep.Hidden)
	assert.Equal(t, []model.BlockedRoute{{Route: "/users", Method: "GET", Title: "Usuarios"}}, rep.Blocked)
	for _, s := range pub.Screens {
		assert.NotEqual(t, id, s.ID)
	}

	d := review.New()
	require.NoError(t, d.SetVisibility(id, model.VisibilityWarning))
	pub, rep, err = applier().Apply(*m, d)
	require.NoError(t, err)
	assert.Empty(t, rep.Hidden)
	assert.Equal(t, model.VisibilityWarning, screenOf(t, pub, id).Visibility)
}

// D-22: a screen that works, with an error of a script or a failed request, is shown with a warning; one that answered
// 5xx, or that nobody saw with something to use, is hidden, and the decision of the dev wins.
func TestREV01_2_ScreenThatWorksWithAMinorError(t *testing.T) {
	for name, c := range map[string]struct {
		errors  []string
		route   string
		decided model.Visibility
		want    model.Visibility
	}{
		"a script":              {errors: []string{"js_error"}, want: model.VisibilityWarning},
		"a script and an image": {errors: []string{"js_error", "failed_request"}, want: model.VisibilityWarning},
		"a script and a 5xx":    {errors: []string{"server_error", "js_error"}, want: model.VisibilityHidden},
		"nothing to use":        {errors: []string{"js_error"}, route: "/users", want: model.VisibilityHidden},
		"hidden by the dev": {errors: []string{"js_error"}, decided: model.VisibilityHidden,
			want: model.VisibilityHidden},
	} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.FLAR(t)
			id := modeltest.ScreenID(t, m, cmp.Or(c.route, "/customers/create")) // nobody saw a control on /users
			i := slices.IndexFunc(m.Screens, func(s model.Screen) bool { return s.ID == id })
			m.Screens[i].TechStatus = model.TechError
			for _, kind := range c.errors {
				f := m.Facts[0]
				f.Subject, f.Predicate, f.Value = id, "error:"+kind, "x"
				f.ID = model.FactID(f.Subject, f.Predicate, f.Value, f.Origin)
				m.Facts = append(m.Facts, f)
			}
			d := review.New()
			if c.decided != "" {
				require.NoError(t, d.SetVisibility(id, c.decided))
			}

			pub, rep, err := applier().Apply(*m, d)

			require.NoError(t, err)
			if c.want == model.VisibilityHidden {
				assert.Equal(t, []string{id}, rep.Hidden)
				return
			}
			assert.Empty(t, rep.Blocked)
			assert.Equal(t, c.want, screenOf(t, pub, id).Visibility)
		})
	}
}

// CA-REV-01.3 (model side): a hidden screen leaves the published model with what hangs from it, and
// no evidence keeps source excerpts.
func TestREV01_3_HiddenScreenIsPruned(t *testing.T) {
	m := modeltest.FLAR(t)
	id := modeltest.ScreenID(t, m, "/customers/create")
	d := review.New()
	require.NoError(t, d.SetVisibility(id, model.VisibilityHidden))

	pub, rep, err := applier().Apply(*m, d)
	require.NoError(t, err)
	assert.Equal(t, []string{id}, rep.Hidden)
	require.NoError(t, model.CheckIntegrity(&pub))
	for _, s := range pub.States {
		assert.NotEqual(t, id, s.Screen)
	}
	for _, f := range pub.Fields {
		assert.NotEqual(t, id, f.Screen)
	}
	for _, f := range pub.Facts {
		assert.NotEqual(t, id, f.Subject)
	}
	for _, e := range pub.Evidence {
		assert.Empty(t, e.Excerpt)
	}
	assert.Less(t, len(pub.States), len(m.States))
	assert.Less(t, len(pub.Transitions), len(m.Transitions))
}

// T-REV-02.1 (CA-REV-02.1): the edit replaces the text in its language only.
func TestREV02_1_EditReplacesOneLanguage(t *testing.T) {
	m := modeltest.FLAR(t)
	id := modeltest.ScreenID(t, m, "/customers")
	d := review.New()
	require.NoError(t, d.SetText(id, "es", review.TextDescription, "Lista de clientes de la tienda",
		review.Fingerprint(m, id)))

	pub, rep, err := applier().Apply(*m, d)
	require.NoError(t, err)
	got := screenOf(t, pub, id)
	assert.Equal(t, "Lista de clientes de la tienda", got.Descriptions["es"])
	assert.Equal(t, screenOf(t, *m, id).Descriptions["en"], got.Descriptions["en"])
	assert.Empty(t, rep.NeedsReview)
}

// CA-REV-02.2 and CA-REV-02.3 at unit level: an edit stays; it is marked only when its element changed.
func TestREV02_EditMarkedWhenElementChanged(t *testing.T) {
	m := modeltest.FLAR(t)
	id := modeltest.ScreenID(t, m, "/customers")
	d := review.New()
	require.NoError(t, d.SetText(id, "es", review.TextDescription, "Clientes", review.Fingerprint(m, id)))
	for i := range m.Screens {
		if m.Screens[i].ID == id {
			m.Screens[i].Title = "Customers (v2)"
		}
	}
	pub, rep, err := applier().Apply(*m, d)
	require.NoError(t, err)
	assert.Equal(t, "Clientes", screenOf(t, pub, id).Descriptions["es"])
	assert.Equal(t, []string{id + ".es"}, rep.NeedsReview)
}

// Field descriptions and flow goals are edited the same way.
func TestREV02_FieldAndFlowTexts(t *testing.T) {
	m := modeltest.FLAR(t)
	fld, flw := m.Fields[0].ID, m.Flows[0].ID
	d := review.New()
	require.NoError(t, d.SetText(fld, "es", review.TextDescription, "Nombre completo", review.Fingerprint(m, fld)))
	require.NoError(t, d.SetText(flw, "es", review.TextGoal, "Registrar un cliente", review.Fingerprint(m, flw)))
	require.ErrorIs(t, d.SetText(flw, "es", review.TextDescription, "x", ""), review.ErrUnknownTarget)

	pub, _, err := applier().Apply(*m, d)
	require.NoError(t, err)
	assert.Equal(t, "Nombre completo", pub.Fields[0].Descriptions["es"])
	assert.Equal(t, "Registrar un cliente", pub.Flows[0].Goal["es"])
	assert.Equal(t, m.Flows[0].Goal["en"], pub.Flows[0].Goal["en"])
}

// T-REV-04.1 (model side): the message of the dev is published on the screen and on the action.
func TestREV04_1_MessageOnScreenAndAction(t *testing.T) {
	m := modeltest.FLAR(t)
	id := modeltest.ScreenID(t, m, "/customers")
	act := m.Actions[0].ID
	d := review.New()
	require.NoError(t, d.SetVisibility(id, model.VisibilityWarning))
	require.NoError(t, d.SetMessage(id, "el cálculo del total está en revisión"))
	require.NoError(t, d.SetMessage(act, "este botón puede fallar"))

	pub, _, err := applier().Apply(*m, d)
	require.NoError(t, err)
	assert.Equal(t, "el cálculo del total está en revisión", screenOf(t, pub, id).DevMessage["es"])
	assert.Equal(t, "este botón puede fallar", pub.Actions[0].DevMessage["es"])
}

// T-REV-05.1 (CA-REV-05.1): three decisions give a file valid against its schema with the three.
func TestREV05_1_ThreeDecisionsFile(t *testing.T) {
	m := modeltest.FLAR(t)
	d := review.New()
	require.NoError(t, d.SetVisibility(modeltest.ScreenID(t, m, "/users"), model.VisibilityHidden))
	require.NoError(t, d.SetMessage(modeltest.ScreenID(t, m, "/dashboard"), "datos de prueba"))
	id := modeltest.ScreenID(t, m, "/customers")
	require.NoError(t, d.SetText(id, "es", review.TextDescription, "Clientes", review.Fingerprint(m, id)))

	path := review.Path(t.TempDir())
	require.NoError(t, review.Save(path, d))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	back, err := review.Parse(data)
	require.NoError(t, err)
	assert.Len(t, back.Screens, 3)
	assert.Equal(t, model.VisibilityHidden, back.Screens[modeltest.ScreenID(t, m, "/users")].Visibility)
	assert.Equal(t, "datos de prueba", back.Screens[modeltest.ScreenID(t, m, "/dashboard")].Message)
	assert.Equal(t, "Clientes", back.Screens[id].Texts["es"].Description)

	again, err := review.Encode(back)
	require.NoError(t, err)
	assert.Equal(t, data, again, "the serialization is stable")
}

// T-REV-05.2 (CA-REV-05.2): applying the file twice gives identical published models.
func TestREV05_2_ApplyIsDeterministic(t *testing.T) {
	m := modeltest.FLAR(t)
	d := review.New()
	require.NoError(t, d.SetVisibility(modeltest.ScreenID(t, m, "/users"), model.VisibilityHidden))
	require.NoError(t, d.SetMessage(m.Actions[0].ID, "en revisión"))

	first, rep1, err := applier().Apply(*m, d)
	require.NoError(t, err)
	second, rep2, err := applier().Apply(*m, d)
	require.NoError(t, err)
	a, err := model.Encode(&first)
	require.NoError(t, err)
	b, err := model.Encode(&second)
	require.NoError(t, err)
	assert.Equal(t, a, b)
	assert.Equal(t, rep1, rep2)

	third, _, err := applier().Apply(first, d)
	require.NoError(t, err)
	c, err := model.Encode(&third)
	require.NoError(t, err)
	assert.Equal(t, a, c, "applying again on the published model changes nothing")
}

func TestParseReportsLineAndField(t *testing.T) {
	data := []byte("version: 1\nscreens:\n  scr_000000000001:\n    visibility: secret\n")
	_, err := review.Parse(data)
	var ve *review.ValidationError
	require.ErrorAs(t, err, &ve)
	require.ErrorIs(t, err, review.ErrInvalid)
	require.NotEmpty(t, ve.Issues)
	assert.Equal(t, 4, ve.Issues[0].Line)
	assert.Equal(t, "screens.scr_000000000001.visibility", ve.Issues[0].Field)

	_, err = review.Parse([]byte("version: 1\nscreens:\n  pantalla: {visibility: hidden}\n"))
	require.ErrorIs(t, err, review.ErrInvalid)
}

func TestLoadMissingFileIsEmpty(t *testing.T) {
	d, err := review.Load(filepath.Join(t.TempDir(), "review.yml"))
	require.NoError(t, err)
	assert.Equal(t, review.New(), d)
}

func TestApplyNeedsLanguage(t *testing.T) {
	_, _, err := review.Applier{}.Apply(*modeltest.FLAR(t), review.New())
	require.ErrorIs(t, err, review.ErrNoLanguage)
}

func TestSchemaCopyIsIdentical(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "schemas", "review.schema.json"))
	require.NoError(t, err)
	assert.Equal(t, data, review.Schema())
}

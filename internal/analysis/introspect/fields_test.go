package introspect_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/introspect"
	"github.com/camtordev/bunji/internal/model"
)

const formOutput = `BUNJI_FIELDS [{"scope":"auth.LoginForm","kind":"form","name":"email","type":"email",` +
	`"rules":[{"kind":"maxLength","params":["64"]},{"kind":"custom","params":["equalTo:email2"]},` +
	`{"kind":"custom"},{"kind":"magic"}]},{"scope":"User","kind":"entity","name":"age"},{"scope":"","name":"x"}]
BUNJI_ROUTES [{"method":"GET","uri":"/login","action":"login","forms":["auth.LoginForm"]}]
`

// CA-ANA-02.1: the forms that a framework lists become facts of their fields with evidence, linked to their route; a
// rule outside the vocabulary or without content is left out.
func TestANA02_1_FormsOfTheFramework(t *testing.T) {
	list, _ := adapter.Introspections(adapters.Files())
	res, err := introspect.New(list, &fakeExec{out: map[string]string{"app": formOutput}}, nil).Run(
		context.Background(), []introspect.Component{{Name: "app", Framework: "flask"}})
	require.NoError(t, err)

	got := map[string]string{}
	for _, f := range res.Facts {
		got[f.Subject+" "+f.Predicate] = f.Value
		require.Len(t, f.Evidence, 1)
		assert.Equal(t, model.EvidenceIntrospection, f.Evidence[0].Kind)
	}
	assert.Equal(t, map[string]string{"route:GET /login route": "login",
		"route:GET /login route.form":      "auth:LoginForm",
		"field:auth:LoginForm.email field": "email", "field:auth:LoginForm.email rule:maxLength": "64",
		"field:auth:LoginForm.email rule:custom": "equalTo:email2", "entity:User.age field": ""}, got)
	require.Len(t, res.Outputs, 2)
	assert.Equal(t, "introspection/app-fields.json", res.Outputs[1].Name)

	var m model.Model
	_, _ = analysis.ToModel(res.Facts, &m)
	assert.Len(t, analysis.FieldClaims(res.Facts, &m, nil), 3, "the type and two rules")
}

// Fields that cannot be read do not lose the routes.
func TestANA02_3_BrokenFieldsKeepTheRoutes(t *testing.T) {
	list, _ := adapter.Introspections(adapters.Files())
	broken := "BUNJI_FIELDS [{\n" + jsonRoutes
	res, err := introspect.New(list, &fakeExec{out: map[string]string{"app": broken}}, nil).Run(
		context.Background(), []introspect.Component{{Name: "app", Framework: "flask"}})
	require.NoError(t, err)

	assert.NotEmpty(t, res.Facts)
	assert.Contains(t, res.Report[0].Error, "fields")
	assert.Equal(t, introspect.OriginIntrospection, res.Report[0].Origin)
}

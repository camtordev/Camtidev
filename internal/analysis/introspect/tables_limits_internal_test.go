package introspect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-ANA-03.1: every demand of the database is a rule of its column, except the length that a framework gives to any
// text and the two values of a flag, which nobody decided for that field.
func TestANA03_1_RulesOfTheColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schema.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"tables":[{"name":"visit","columns":[
{"name":"patient_id","references":"patient.id"},{"name":"phone","maxLength":20,"key":"unique"},
{"name":"title","maxLength":255},{"name":"open","values":["0","1"]},{"name":"state","values":["open","closed"]},
{"name":"rating","min":1,"max":5}]}]}`), 0o600))

	fields, err := columnRules(path)

	require.NoError(t, err)
	got := map[string][]FieldRule{}
	for _, f := range fields {
		got[f.Name] = f.Rules
	}
	assert.Equal(t, map[string][]FieldRule{"patient_id": {{Kind: "exists", Params: []string{"patient", "id"}}},
		"phone": {{Kind: "unique"}, {Kind: "maxLength", Params: []string{"20"}}}, "title": nil, "open": nil,
		"state":  {{Kind: "enum", Params: []string{"open", "closed"}}},
		"rating": {{Kind: "max", Params: []string{"5"}}, {Kind: "min", Params: []string{"1"}}}}, got)
}

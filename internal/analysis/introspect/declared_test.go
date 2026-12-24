package introspect_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/introspect"
)

// CA-ANA-04.1: the rules that Laravel gets from another class are asked to the running application; a component without
// that script is not asked, and one that fails keeps what there is.
func TestANA04_1_DeclaredFieldsOfLaravel(t *testing.T) {
	exec := &fakeExec{out: map[string]string{"web": "notice\nBUNJI_FIELDS " +
		`[{"scope":"CreateNewUser@create","kind":"form","name":"email",` +
		`"rules":[{"kind":"maxLength","params":["255"]}]}]` + "\n"}}
	comps := []introspect.Component{{Name: "web", Framework: "laravel"}, {Name: "api", Framework: "spring"}}
	var res introspect.Result

	require.NoError(t, introspect.New(embedded(t), exec, nil).DeclaredFields(context.Background(), comps, &res))

	require.Len(t, exec.calls, 1)
	assert.Contains(t, exec.calls[0], "web: php -r ")
	require.Len(t, res.Facts, 2)
	assert.Equal(t, "field:CreateNewUser@create.email", res.Facts[1].Subject)
	assert.Equal(t, "rule:maxLength", res.Facts[1].Predicate)
	assert.Equal(t, "255", res.Facts[1].Value)

	res = introspect.Result{}
	require.NoError(t, introspect.New(embedded(t), &fakeExec{}, nil).DeclaredFields(context.Background(), comps, &res))
	assert.Empty(t, res.Facts)
}

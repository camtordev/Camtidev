package cascade_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
)

// CA-EJE-03.3, D-25: with the system running, a model changes the recipe with the same operations and the same limits
// of the repair agent: a rejected one changes nothing.
func TestEJE03_AmendTakesTheOperationsOfTheRepair(t *testing.T) {
	rc := oneApp()
	ops := []json.RawMessage{
		json.RawMessage(`{"op":"set_env","component":"app","name":"PIP_TRUSTED_HOST","value":"x"}`),
		json.RawMessage(`{"op":"write_recipe_file","path":"x","content":"y"}`)}

	next, rejected, changed := cascade.Amend(rc, ops)
	assert.False(t, changed)
	assert.Len(t, rejected, 2)
	assert.Equal(t, rc, next)

	next, rejected, changed = cascade.Amend(rc, []json.RawMessage{
		json.RawMessage(`{"op":"set_env","component":"app","name":"LANG","value":"es"}`)})
	assert.True(t, changed)
	assert.Empty(t, rejected)
	c, ok := next.Component("app")
	require.True(t, ok)
	assert.Equal(t, "es", c.Env["LANG"])
}

package cascade_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-EJE-05.4: a recipe the dev wrote by hand has no lock hash and is respected like an edited one: when it fails,
// its error is final. Before, it counted as stale, so its failure was dropped and the cascade built something else.
func TestEJE05_4_HandwrittenRecipeIsRespected(t *testing.T) {
	in := input(project(t, nodeApp))
	in.Previous = &recipe.Recipe{Version: 1, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Port: 3000}}}
	l := &executiontest.Launcher{UpErrors: []error{startFailure("boom")}}

	_, err := cascade.Cascade{Launcher: l}.Run(context.Background(), in)

	require.ErrorIs(t, err, cascade.ErrNotStarted)
	assert.Len(t, l.Started, 1, "no fallback over the recipe of the dev")

	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), in)
	require.NoError(t, err)
	assert.True(t, res.Reused)
	assert.Equal(t, lock, res.Recipe.LockHash, "once it works it is saved with the lock hash")
}

// HU-ANA-02: a recipe written by hand that names no framework gets the detected one, since the seed and the list of
// routes depend on it (sample_app showed no guard); one that it names is kept.
func TestANA02_RecipeWithoutFrameworkGetsTheDetectedOne(t *testing.T) {
	for given, want := range map[string]string{"": "express", "custom": "custom"} {
		in := input(project(t, map[string]string{"package.json": `{"scripts":{"start":"node a.js"},` +
			`"dependencies":{"express":"4"}}`}))
		in.Previous = &recipe.Recipe{Version: 1, Method: recipe.MethodRailpack,
			Components: []recipe.Component{{Name: "app", Path: ".", Port: 3000, Framework: given}}}

		res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), in)

		require.NoError(t, err)
		assert.Equal(t, want, res.Recipe.Components[0].Framework)
	}
}

package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// A candidate that makes things worse leaves the recipe, and the next ones come from the failure that it hid
// (WorkHub-AI, where a package that does not exist stopped every later build).
func TestEJE03_ACandidateThatMakesItWorseIsUndone(t *testing.T) {
	g, ctx := NewGuide(nil, nil, nil), context.Background()
	rc := recipe.Recipe{Version: 1, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Language: "python", Port: 8080}}}
	start := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Err: sandbox.ErrBuild,
		Log: "ImportError: libfoo.so.1: cannot open shared object file: No such file or directory"}
	tried, ok := g.Next(ctx, rc, start)
	require.True(t, ok)
	require.False(t, sameRecipe(rc, tried))

	build := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "E: Unable to locate package libfoo-dev"}
	back, f := g.Undo("", tried, build)
	assert.True(t, sameRecipe(rc, back))
	assert.Same(t, start, f)

	again, f := g.Undo("", tried, build)
	assert.True(t, sameRecipe(tried, again), "only the last candidate is undone, once")
	assert.Same(t, build, f)
}

// The libraries of a graphics card are a warning of the programs that can use one.
func TestEJE03_NoPackageForAGraphicsCard(t *testing.T) {
	log := "Could not load dynamic library 'libcuda.so.1'; dlerror: libcuda.so.1: cannot open shared object file"
	assert.Empty(t, systemPackageCandidates(recipe.Recipe{}, &sandbox.Failure{Log: log}, recipe.Component{}, ""))
}

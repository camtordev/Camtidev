package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// TestEJE09_OnlyRenderedRecipesAreIsolated: a project with its own compose file keeps its network (HU-EJE-09).
func TestEJE09_OnlyRenderedRecipesAreIsolated(t *testing.T) {
	open := &Engine{deps: Deps{}}
	closed := &Engine{deps: Deps{Isolation: &sandbox.Isolation{}}}
	rendered := recipe.Recipe{}
	own := recipe.Recipe{Compose: &recipe.Compose{}}
	assert.False(t, open.isolated(rendered))
	assert.True(t, closed.isolated(rendered))
	assert.False(t, closed.isolated(own))
}

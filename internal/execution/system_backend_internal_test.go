package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-DAT-02.1: the commands of an application with a frontend and one backend belong to the backend, also when the
// browser calls it by its whole address and the gateway has no route for it.
func TestDAT02_1_BackendWithoutRoute(t *testing.T) {
	rc := recipe.Recipe{Gateway: &recipe.Gateway{Default: "client"},
		Components: []recipe.Component{{Name: "client"}, {Name: "server"}}}
	assert.Equal(t, "server", onlyBackend(rc))

	rc.Components = append(rc.Components, recipe.Component{Name: "worker"})
	assert.Empty(t, onlyBackend(rc), "nothing says which one")
}

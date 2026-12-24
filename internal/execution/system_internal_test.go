package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-DAT-02: behind a gateway the commands of the application, its seeders and its users, run in the backend: the
// gateway has neither the code nor the framework.
func TestDAT02_CommandsRunInTheBackend(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "frontend", Framework: "react", Port: 80},
		{Name: "api", Framework: "laravel", Port: 8080}},
		Gateway: &recipe.Gateway{Port: 8080, Default: "frontend",
			Routes: []recipe.Route{{Prefix: "/api", Component: "api"}}}}
	run := &sandbox.Running{Compose: &sandbox.Compose{}}

	sys := newSystem(sandbox.Target{}, rc, run, nil, false)
	assert.Equal(t, recipe.GatewayName, sys.Web)
	assert.Equal(t, "api", sys.WebComponent())
	assert.Equal(t, "laravel", sys.WebFramework())

	rc.Gateway, rc.Components = nil, rc.Components[1:]
	sys = newSystem(sandbox.Target{}, rc, run, nil, false)
	assert.Equal(t, "api", sys.WebComponent())
	assert.Equal(t, "laravel", sys.WebFramework())
}

package recipe_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/recipe"
)

func withGateway() recipe.Recipe {
	rc := sample()
	rc.Components = []recipe.Component{
		{Name: "frontend", Path: "frontend", Framework: "vite", Port: 80},
		{Name: "backend", Path: "backend", Framework: "spring", Port: 8080},
	}
	rc.Gateway = &recipe.Gateway{Image: "caddy:2@sha256:1", Port: 80, Default: "frontend",
		Routes: []recipe.Route{{Prefix: "/api", Component: "backend"}}}
	rc.Health = recipe.Health{}
	return rc
}

// TestEJE08_GatewayRoundTrip: the gateway of a recipe (RP-03) survives saving and loading and is valid
// against the schema.
func TestEJE08_GatewayRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), recipe.FileName)
	require.NoError(t, recipe.Save(path, withGateway()))

	got, err := recipe.Load(path)

	require.NoError(t, err)
	require.NotNil(t, got.Gateway)
	assert.Equal(t, "/api", got.Gateway.Routes[0].Prefix)
}

// TestEJE08_GatewayIsTheWebEntry: with a gateway, the web entry is the gateway and its port.
func TestEJE08_GatewayIsTheWebEntry(t *testing.T) {
	rc := withGateway()
	rc.Normalize()

	assert.Equal(t, recipe.GatewayName, rc.WebName())
	assert.Equal(t, 80, rc.WebPort())
}

// TestEJE08_ParseRejectsRouteWithoutPrefix: a route needs an absolute prefix and a component.
func TestEJE08_ParseRejectsRouteWithoutPrefix(t *testing.T) {
	bad := "version: 1\nmethod: railpack\ngateway:\n  image: caddy:2\n  port: 80\n  default: web\n" +
		"  routes:\n    - {prefix: api, component: backend}\n"

	_, err := recipe.Parse([]byte(bad))

	assert.ErrorIs(t, err, recipe.ErrInvalid)
}

// TestEJE08_CloneCopiesGateway: a draft can change its gateway without touching the original.
func TestEJE08_CloneCopiesGateway(t *testing.T) {
	rc := withGateway()
	clone := rc.Clone()
	clone.Gateway.Routes[0].Prefix = "/v2"

	assert.Equal(t, "/api", rc.Gateway.Routes[0].Prefix)
}

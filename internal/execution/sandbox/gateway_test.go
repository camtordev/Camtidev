package sandbox_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func gatewayRecipe() recipe.Recipe {
	rc := recipe.Recipe{Method: recipe.MethodRailpack,
		Components: []recipe.Component{
			{Name: "frontend", Path: "frontend", Image: "img/f", Port: 80},
			{Name: "backend", Path: "backend", Image: "img/b", Port: 8080},
		},
		Gateway: &recipe.Gateway{Image: "caddy:2@sha256:1", Port: 80, Default: "frontend",
			Routes: []recipe.Route{{Prefix: "/api", Component: "backend"}}}}
	rc.Normalize()
	return rc
}

// TestEJE08_CaddyfileRoutesPrefixesToComponents: the gateway sends the API prefix to the backend and
// everything else to the frontend (CA-EJE-08.1, 08.2).
func TestEJE08_CaddyfileRoutesPrefixesToComponents(t *testing.T) {
	rc := gatewayRecipe()

	got, err := sandbox.Caddyfile(*rc.Gateway, rc.Components)

	require.NoError(t, err)
	text := string(got)
	assert.Contains(t, text, "path /api /api/*")
	assert.Contains(t, text, "reverse_proxy backend:8080")
	assert.Contains(t, text, "reverse_proxy frontend:80")
	assert.Less(t, strings.Index(text, "backend:8080"), strings.Index(text, "frontend:80"),
		"routes come before the default")
}

// TestEJE08_CaddyfileRejectsUnknownComponent: a route to a component that does not exist is an error.
func TestEJE08_CaddyfileRejectsUnknownComponent(t *testing.T) {
	rc := gatewayRecipe()
	rc.Gateway.Routes[0].Component = "ghost"

	_, err := sandbox.Caddyfile(*rc.Gateway, rc.Components)

	assert.ErrorIs(t, err, sandbox.ErrGateway)
}

// TestEJE08_RenderRecipeAddsGatewayService: the compose file has one gateway service that publishes the
// web port on loopback, mounts the Caddyfile and waits for the components.
func TestEJE08_RenderRecipeAddsGatewayService(t *testing.T) {
	rc := gatewayRecipe()

	out, err := sandbox.RenderRecipe("p", "run-1", rc, map[string]map[string]string{})

	require.NoError(t, err)
	var parsed struct {
		Services map[string]struct {
			Image     string
			Ports     []string
			Volumes   []string
			DependsOn map[string]any `yaml:"depends_on"`
		}
	}
	require.NoError(t, yaml.Unmarshal(out, &parsed))
	gw, ok := parsed.Services[recipe.GatewayName]
	require.True(t, ok, string(out))
	assert.Equal(t, "caddy:2@sha256:1", gw.Image)
	assert.Equal(t, []string{"127.0.0.1::80"}, gw.Ports)
	assert.Equal(t, []string{"./" + sandbox.CaddyfileName + ":/etc/caddy/Caddyfile:ro"}, gw.Volumes)
	assert.Contains(t, gw.DependsOn, "frontend")
	assert.Contains(t, gw.DependsOn, "backend")
}

// D-18, HU-EJE-08: the gateway itself refuses the tunnels to the sites outside, before any route to a component.
func TestEJE08_GatewayRefusesTunnels(t *testing.T) {
	rc := gatewayRecipe()

	got, err := sandbox.Caddyfile(*rc.Gateway, rc.Components)

	require.NoError(t, err)
	text := string(got)
	assert.Contains(t, text, "@tunnel method CONNECT\n\thandle @tunnel {\n\t\trespond 502\n\t}")
	assert.Less(t, strings.Index(text, "@tunnel"), strings.Index(text, "reverse_proxy"))
}

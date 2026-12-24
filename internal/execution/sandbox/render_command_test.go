package sandbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// CA-EJE-07.1: a background process and a component with its own command replace the entrypoint of their image, which
// would run only the first word of it; a component without one keeps the start of its image.
func TestEJE07_1_CommandsReplaceTheEntrypoint(t *testing.T) {
	rc := recipe.Recipe{Method: recipe.MethodRailpack, Components: []recipe.Component{
		{Name: "app", Path: ".", Image: "bunji/x-app:latest", Port: 8080},
		{Name: "api", Path: "api", Image: "bunji/x-api:latest", Port: 9000, Command: "node api.js"}},
		Processes: []recipe.Process{{Name: "proc-queue", Component: "app", Command: "php artisan queue:work"}}}

	out, err := sandbox.RenderRecipe("bunji-x", "bunji-x", rc, map[string]map[string]string{})

	require.NoError(t, err)
	var cf struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	require.NoError(t, yaml.Unmarshal(out, &cf))
	assert.NotContains(t, cf.Services["app"], "entrypoint")
	assert.NotContains(t, cf.Services["app"], "command")
	for name, command := range map[string]string{"proc-queue": "php artisan queue:work", "api": "node api.js"} {
		assert.Equal(t, []any{"/usr/bin/env"}, cf.Services[name]["entrypoint"], name)
		assert.Equal(t, []any{"sh", "-c", command}, cf.Services[name]["command"], name)
	}
}

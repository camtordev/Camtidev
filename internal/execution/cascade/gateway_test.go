package cascade

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/recipe"
)

func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return root
}

// TestEJE08_DetectFindsAPIVariable: the frontend's API variable comes from its .env.example (RP-03).
func TestEJE08_DetectFindsAPIVariable(t *testing.T) {
	src := writeProject(t, map[string]string{
		"frontend/package.json": `{"dependencies":{"react":"19"},"devDependencies":{"vite":"7"}}`,
		"frontend/.env.example": "# comment\nVITE_APP_TITLE=Demo\nVITE_API_URL=http://localhost:8080\n",
		"backend/package.json":  `{"dependencies":{"express":"5"}}`,
		"backend/.env.example":  "PORT=8080\n",
	})

	rep, err := Detect(src)

	require.NoError(t, err)
	require.Len(t, rep.Components, 2)
	assert.Equal(t, "VITE_API_URL", rep.Components[0].APIVar)
	assert.Empty(t, rep.Components[1].APIVar)
}

// TestEJE08_DraftAddsGatewayForFrontendAndBackend: a frontend with an API variable and a backend get one
// gateway, the frontend is built with the same origin (empty value) and the web entry is the gateway
// (CA-EJE-08.1, 08.2).
func TestEJE08_DraftAddsGatewayForFrontendAndBackend(t *testing.T) {
	rep := Report{Components: []Component{
		{Path: "frontend", Language: "javascript", Framework: "vite", Port: 8080, APIVar: "VITE_API_URL"},
		{Path: "backend", Language: "java", Framework: "spring", Port: 8081},
	}}

	rc, err := draftRailpack(rep, "p")

	require.NoError(t, err)
	require.NotNil(t, rc.Gateway)
	assert.Equal(t, "frontend", rc.Gateway.Default)
	assert.Equal(t, []recipe.Route{{Prefix: "/api", Component: "backend"}}, rc.Gateway.Routes)
	assert.Equal(t, "", rc.Components[0].BuildEnv["VITE_API_URL"])
	_, set := rc.Components[0].BuildEnv["VITE_API_URL"]
	assert.True(t, set, "the variable is set to the empty string, not left out")
	assert.Equal(t, recipe.GatewayName, rc.WebName())
}

// TestEJE08_DraftWithoutBackendHasNoGateway: a lone frontend needs no gateway.
func TestEJE08_DraftWithoutBackendHasNoGateway(t *testing.T) {
	rep := Report{Components: []Component{
		{Path: ".", Language: "javascript", Framework: "vite", Port: 8080, APIVar: "VITE_API_URL"}}}

	rc, err := draftRailpack(rep, "p")

	require.NoError(t, err)
	assert.Nil(t, rc.Gateway)
}

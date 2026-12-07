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
// gateway, the frontend is built with the same-origin marker and the web entry is the gateway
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
	assert.Equal(t, SameOriginMarker, rc.Components[0].BuildEnv["VITE_API_URL"],
		"an empty value does not survive the build, so a marker is compiled and stripped afterwards")
	assert.Equal(t, []string{SameOriginMarker}, rc.Components[0].StripOrigins)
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

// TestEJE08_DetectFindsHardcodedAPIOrigin: a frontend without API variable that has its backend origin
// written in the code is detected (CA-EJE-08.3).
func TestEJE08_DetectFindsHardcodedAPIOrigin(t *testing.T) {
	src := writeProject(t, map[string]string{
		"frontend/package.json": `{"dependencies":{"react":"19"},"devDependencies":{"vite":"7"}}`,
		"frontend/src/api.js":   "const API_ROOT = 'https://conduit.example.io/api';\nexport const x = 1;\n",
		"frontend/src/cdn.js":   "const font = 'https://fonts.example.com/css';\n",
		"backend/package.json":  `{"dependencies":{"express":"5"}}`,
	})

	rep, err := Detect(src)

	require.NoError(t, err)
	assert.Empty(t, rep.Components[0].APIVar)
	assert.Equal(t, "https://conduit.example.io", rep.Components[0].HardcodedAPI)
}

// TestEJE08_DraftStripsHardcodedOrigin: the hardcoded origin is removed from the built files and no build
// variable is invented (CA-EJE-08.3).
func TestEJE08_DraftStripsHardcodedOrigin(t *testing.T) {
	rep := Report{Components: []Component{
		{Path: "frontend", Language: "javascript", Framework: "vite", Port: 8080,
			HardcodedAPI: "http://localhost:3000"},
		{Path: "backend", Language: "javascript", Framework: "express", Port: 3000},
	}}

	rc, err := draftRailpack(rep, "p")

	require.NoError(t, err)
	require.NotNil(t, rc.Gateway)
	assert.Equal(t, []string{"http://localhost:3000"}, rc.Components[0].StripOrigins)
	assert.Empty(t, rc.Components[0].BuildEnv)
}

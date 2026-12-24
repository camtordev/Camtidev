package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-DAT-01.3: the MongoDB address written in the code of a Node application goes to the sandbox too. The hook is
// loaded in its component and its processes, with the options of the project kept, and in nothing else.
func TestDAT01_3_MongoAddressInTheCodeGoesToTheSandbox(t *testing.T) {
	rc := recipe.Recipe{Services: []recipe.Service{MongoService(DBService)}, Components: []recipe.Component{
		{Name: "app", Language: "javascript", Port: 3000}, {Name: "ml", Language: "python", Port: 8000}},
		Processes: []recipe.Process{{Name: "worker", Component: "app", Command: "node worker.js"}}}
	env := map[string]map[string]string{"app": {"NODE_OPTIONS": "--max-old-space-size=512"}, "ml": {}}
	dir := t.TempDir()

	require.NoError(t, redirectMongo(rc, dir, env))
	out, err := RenderRecipe("p", "r", rc, env)
	require.NoError(t, err)

	assert.Equal(t, "--max-old-space-size=512 --require /etc/bunji/mongo-redirect.cjs", env["app"]["NODE_OPTIONS"])
	assert.Equal(t, MongoURI(DBService), env["app"]["BUNJI_MONGO_URI"])
	assert.Empty(t, env["ml"])
	services := parseServices(t, out)
	mount := []string{"./mongo-redirect.cjs:/etc/bunji/mongo-redirect.cjs:ro"}
	assert.Equal(t, mount, services["app"].Volumes)
	assert.Equal(t, mount, services["worker"].Volumes)
	assert.Empty(t, services["ml"].Volumes)
	info, err := os.Stat(filepath.Join(dir, "mongo-redirect.cjs"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
}

// Without MongoDB in the recipe nothing changes.
func TestDAT01_3_NoHookWithoutMongo(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "javascript"}}}
	env := map[string]map[string]string{"app": {}}

	require.NoError(t, redirectMongo(rc, t.TempDir(), env))

	assert.Empty(t, env["app"])
}

func parseServices(t *testing.T, data []byte) map[string]composeService {
	t.Helper()
	var cf composeFile
	require.NoError(t, yaml.Unmarshal(data, &cf))
	return cf.Services
}

// A container that does not mount the hook must not load it: Node would stop at start.
func TestWithoutMongoHook(t *testing.T) {
	rc := recipe.Recipe{Services: []recipe.Service{MongoService(DBService)},
		Components: []recipe.Component{{Name: "app", Language: "javascript"}, {Name: "api", Language: "typescript"}}}
	env := map[string]map[string]string{"app": {"NODE_OPTIONS": "--no-warnings"}, "api": {"A": "b"}}
	require.NoError(t, redirectMongo(rc, t.TempDir(), env))

	assert.Equal(t, map[string]string{"NODE_OPTIONS": "--no-warnings"}, WithoutMongoHook(env["app"]))
	assert.Equal(t, map[string]string{"A": "b"}, WithoutMongoHook(env["api"]))
	assert.Contains(t, env["app"], "BUNJI_MONGO_URI", "the given environment does not change")
}

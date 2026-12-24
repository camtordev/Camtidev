package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// HU-EJE-02: a marked database mounts the SQL files of the project, and is ready only when it finished with them.
func TestEJE02_DatabaseWithTheSQLOfTheProject(t *testing.T) {
	src, work := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "app.sql"), []byte("CREATE TABLE a (id INT);\n"), 0o600))
	for engine, loader := range map[string]string{EngineMySQL: "docker_process_sql --force",
		EnginePostgres: `psql -X -q -o /dev/null -U "$POSTGRES_USER"`} {
		db, ok := DatabaseService(engine)
		require.True(t, ok)
		rc := recipe.Recipe{Version: 1, Services: []recipe.Service{db}}
		plain, err := RenderRecipe("p", "r", rc, nil)
		require.NoError(t, err)
		assert.NotContains(t, string(plain), initFolder)

		require.True(t, WithProjectSQL(&rc, src))
		assert.NotContains(t, db.Env, loadsSQL, "the service given is not changed")
		require.NoError(t, writeProjectSQL(rc, Target{SrcDir: src, WorkDir: work}))
		script, err := os.ReadFile(filepath.Join(work, sqlScriptName))
		require.NoError(t, err)
		assert.Contains(t, string(script), "CREATE TABLE a")
		sh, err := os.ReadFile(filepath.Join(work, sqlLoaderName))
		require.NoError(t, err)
		assert.Contains(t, string(sh), loader)
		out, err := RenderRecipe("p", "r", rc, nil)
		require.NoError(t, err)
		assert.Contains(t, string(out), "./"+sqlLoaderName+":"+initFolder+sqlLoaderName+":ro")
		assert.Contains(t, string(out), "127.0.0.1", "ready on the network")
	}
}

// HU-EJE-06: an example of the variables written as JSON is read as the usual one (placement-cell).
func TestEJE06_ExampleInJSON(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "ENV_FORMAT.json"),
		[]byte(`{"ASSET_PATH":"./assets","PORT":3000,"note":"x","DB":"[your database name]","LIST":["a"]}`), 0o600))
	vars, err := ReadExample(src, "missing")
	require.NoError(t, err)
	assert.Equal(t, []Var{{Key: "ASSET_PATH", Value: "./assets"}, {Key: "DB"}, {Key: "PORT", Value: "3000"}}, vars)

	usual := filepath.Join(src, ".env.example")
	require.NoError(t, os.WriteFile(usual, []byte("A=[your name] # e.g. x\nB=[a]\n"), 0o600))
	vars, err = ReadExample(src, ".")
	require.NoError(t, err)
	assert.Equal(t, []Var{{Key: "A"}, {Key: "B", Value: "[a]"}}, vars, "the usual name goes first")
}

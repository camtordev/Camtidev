package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// HU-EJE-06: each database that a Rails application names gets its own address in the sandbox (FitPlan); with only one,
// there is nothing to add.
func TestEJE06_RailsWithSeveralDatabases(t *testing.T) {
	vars := func(engine, file string) map[string]string {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "config"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config", "database.yml"), []byte(file), 0o600))
		db, _ := DatabaseService(engine)
		out := map[string]string{}
		railsDatabases(out, recipe.Recipe{Services: []recipe.Service{db}}, dir)
		return out
	}
	const several = "default: &default\n  adapter: postgresql\n  variables:\n    statement_timeout: 5\n" +
		"development:\n  primary: &main\n    <<: *default\n  cache: # of Solid Cache\n    <<: *main\n" +
		"  queue:\n\n    <<: *main\nproduction:\n  primary:\n    <<: *default\n  queue: &q\n    <<: *default\n"

	assert.Equal(t, map[string]string{"CACHE_DATABASE_URL": "postgresql://sandbox:sandbox@db:5432/app_cache",
		"QUEUE_DATABASE_URL": "postgresql://sandbox:sandbox@db:5432/app_queue"}, vars("postgresql", several))
	assert.Equal(t, "mysql2://root:sandbox@db:3306/app_queue", vars("mysql", several)["QUEUE_DATABASE_URL"])
	assert.Empty(t, vars("postgresql", "default: &default\n  adapter: postgresql\n  pool: 5\ntest:\n  <<: *default\n"))
}

package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEJE02_LaravelBuildsWithoutItsCaches(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plan.json")
	require.NoError(t, os.WriteFile(file, []byte(railpackPHPPlan), 0o600))
	require.NoError(t, allowNoCache(file))
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(data), `{"cmd":"sh -c 'php artisan config:cache || true'"},{"cmd":"npm run build"}`)
	assert.NoError(t, allowNoCache(filepath.Join(t.TempDir(), "none.json")))
}

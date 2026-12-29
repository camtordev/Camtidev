package sandbox

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEJE02_EarlyReadsOfLaravel(t *testing.T) {
	dir := t.TempDir()
	env := map[string]map[string]string{"app": {EarlyReadsEnv: "1", "A": "b"}, "other": {}}
	require.NoError(t, allowEarlyReads(dir, env))
	assert.FileExists(t, filepath.Join(dir, earlyReadsName))
	assert.FileExists(t, filepath.Join(dir, earlyReadsIni))
	assert.Equal(t, ":/etc/bunji/php/", env["app"][phpScanDir])
	assert.Empty(t, env["other"])
	assert.Len(t, hookVolumes(env["app"]), 2)
	assert.Equal(t, map[string]string{"A": "b"}, WithoutHooks(env["app"]))
}

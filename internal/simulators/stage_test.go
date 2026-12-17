package simulators_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/simulators"
	"github.com/camtordev/bunji/internal/simulators/ca"
)

// T-SIM-01.4 (U): the authority is created in the workspace and what the containers mount is only the public
// certificate; the key never leaves the authority folder.
func TestSIM01_StageWritesTheAuthorityAndTheTrustFiles(t *testing.T) {
	dir := t.TempDir()
	st := simulators.NewStage(func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) })
	assert.Equal(t, simulators.StageName, st.Name())
	assert.Empty(t, st.Inputs())
	require.NoError(t, st.Run(t.Context(), pipeline.StageEnv{Dir: dir}))

	files := []string{"ca/" + ca.CertFile, "ca/" + ca.KeyFile, "trust/" + ca.CertFile, "trust/" + ca.PHPIniName}
	for _, f := range files {
		_, err := os.Stat(filepath.Join(dir, f))
		assert.NoError(t, err, f)
	}
	info, err := os.Stat(filepath.Join(dir, "trust", ca.CertFile))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm(), "any user of a container must be able to read it")
	tdir, err := os.Stat(filepath.Join(dir, "trust"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), tdir.Mode().Perm())
	entries, err := os.ReadDir(filepath.Join(dir, "trust"))
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotEqual(t, ca.KeyFile, e.Name())
	}
	authority, err := ca.Load(filepath.Join(dir, "ca"), nil)
	require.NoError(t, err)
	public, err := os.ReadFile(filepath.Join(dir, "trust", ca.CertFile))
	require.NoError(t, err)
	assert.Equal(t, authority.CertPEM(), public)
}

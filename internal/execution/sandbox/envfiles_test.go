package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EJE-01.1: the override points each service to the env file that Bunji wrote, and to its other ones where they are.
func TestEJE01_1_OverrideOfTheEnvFiles(t *testing.T) {
	src, work := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "own.env"), []byte("A=1\n"), 0o600))
	pc, err := ParseProjectCompose([]byte("services:\n  web:\n    env_file: [own.env, .env]\n    ports: ['80']\n" +
		"  db:\n    env_file: own.env\n"))
	require.NoError(t, err)
	require.NoError(t, WriteEnvFile(work, ".env", map[string]string{"B": "2"}))
	pc.EnvPaths, err = pc.envPaths(src, work, "compose.yml")
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"web": {filepath.Join(src, "own.env"),
		filepath.Join(work, "project-env", ".env")}}, pc.EnvPaths)
	out, err := RenderOverride(pc, "web", 80, "run")
	require.NoError(t, err)
	assert.Contains(t, string(out), "env_file: !override\n      - \""+filepath.Join(src, "own.env")+"\"\n")
}

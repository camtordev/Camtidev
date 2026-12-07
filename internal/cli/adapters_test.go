package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
)

// T-ANA-06.3 (CLI): the adapters command lists each adapter with its version and frameworks.
func TestAdaptersCommand(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "bad"), 0o750))
	bad := []byte("id: bad\nversion: 1\nbogus: 1\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad", "adapter.yaml"), bad, 0o600))
	h := newHarness(t)
	h.deps.AdaptersDir = dir

	require.Equal(t, cli.ExitOK, h.run("adapters", "--json"), h.stderr.String())
	validateAgainstSchema(t, "adapters.schema.json", h.stdout.Bytes())
	var rep struct {
		Adapters []struct {
			ID, Origin string
			Version    int
			Frameworks []string
		}
		Problems []struct{ File string }
	}
	require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &rep))
	require.Len(t, rep.Adapters, 3)
	assert.Equal(t, "laravel", rep.Adapters[0].ID)
	assert.Equal(t, []string{"laravel"}, rep.Adapters[0].Frameworks)
	assert.Equal(t, "embedded", rep.Adapters[0].Origin)
	require.Len(t, rep.Problems, 1)
	assert.Equal(t, "bad/adapter.yaml", rep.Problems[0].File)

	require.Equal(t, cli.ExitOK, h.run("--lang", "en", "adapters"))
	assert.Contains(t, h.stdout.String(), "laravel v1")
	assert.Contains(t, h.stdout.String(), "adapter not loaded, bad/adapter.yaml")
}

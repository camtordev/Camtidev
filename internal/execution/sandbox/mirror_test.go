package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func planWith(t *testing.T, config string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"steps": []any{map[string]any{"name": miseStep,
		"assets":   map[string]any{miseConfig: config},
		"commands": []any{map[string]any{"path": "/mise/shims"}, map[string]any{"cmd": installTools}}}}})
	require.NoError(t, err)
	file := filepath.Join(t.TempDir(), "plan.json")
	require.NoError(t, os.WriteFile(file, data, 0o600))
	return file
}

func TestEJE02_DownloadsHaveASecondPlace(t *testing.T) {
	file := planWith(t, "[tools]\n  java = \"17\"\n  maven = \"3.9.16\"\n\n[settings]\n  paranoid = true\n")
	require.NoError(t, adaptDownloads(file))
	var doc struct {
		Steps []struct {
			Assets   map[string]string
			Commands []map[string]string
		}
	}
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &doc))
	config := doc.Steps[0].Assets[miseConfig]
	assert.Contains(t, config, "paranoid = true", "the sums of the files are still checked")
	assert.Contains(t, config, "[settings.url_replacements]\n"+
		"\"https://archive.apache.org/dist/\" = \"https://dlcdn.apache.org/\"\n")
	assert.Equal(t, installTwice, doc.Steps[0].Commands[1]["cmd"])

	other := planWith(t, "[tools]\n  node = \"22.1.0\"\n")
	before, err := os.ReadFile(other)
	require.NoError(t, err)
	require.NoError(t, adaptDownloads(other))
	after, err := os.ReadFile(other)
	require.NoError(t, err)
	assert.Equal(t, before, after, "a plan without those tools stays as it is")
	assert.NoError(t, adaptDownloads(filepath.Join(t.TempDir(), "none.json")))
}

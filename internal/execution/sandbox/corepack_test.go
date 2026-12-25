package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-EJE-02: the plan installs the Corepack that takes its own Node: the last one stops with Node 20 (mood_opus).
func TestEJE02_CorepackOfItsNode(t *testing.T) {
	for node, want := range map[string]string{"20.12.2": "0.34", "20.9.0": "0.24", "18.20.4": "0.24", "16.20.2": "0.20",
		"14.21.3": "0.17", "22.12.0": "0.34", "22.23.0": "latest", "23.1.0": "0.33", "24.3.0": "0.34",
		"24.18.0": "latest", "26.1.0": "latest"} {
		plan := filepath.Join(t.TempDir(), "plan.json")
		text := func(v string) string {
			return `{"a":"[tools]\n  node = \"` + node + `\"\n  ruby = \"3.3.5\"","cmd":"` +
				`sh -c 'npm i -g corepack@` + v + ` && corepack enable'"}`
		}
		require.NoError(t, os.WriteFile(plan, []byte(text("latest")), 0o600))

		require.NoError(t, adaptCorepack(plan))

		data, err := os.ReadFile(plan)
		require.NoError(t, err)
		assert.Equal(t, text(want), string(data), node)
	}
}

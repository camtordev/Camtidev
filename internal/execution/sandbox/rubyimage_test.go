package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-EJE-02: a component that needs an old Ruby runs on its official image: the plan installs no language and loads no
// library that the image does not have (todo-rails-angular).
func TestEJE02_RubyOnItsImage(t *testing.T) {
	const planned = `{"steps": [
		{"name": "packages:apt:build", "inputs": [{"image": "builder"}], "commands": [{"cmd": "apt-get install x"}]},
		{"name": "packages:mise", "inputs": [{"step": "packages:apt:build"}], "commands": [{"cmd": "mise install"}]},
		{"name": "install", "inputs": [{"step": "packages:mise"}], "commands": [{"cmd": "bundle install"}],
		 "variables": {"LD_PRELOAD": "libjemalloc.so.2", "GEM_HOME": "/g"}},
		{"name": "packages:apt:runtime", "inputs": [{"image": "runtime"}]}],
		"deploy": {"base": {"step": "packages:apt:runtime"}, "variables": {"LD_PRELOAD": "libjemalloc.so.2"},
		 "inputs": [{"step": "packages:mise", "include": ["/mise"]}, {"step": "install", "include": ["/g"]}]}}`
	plan := filepath.Join(t.TempDir(), "plan.json")
	require.NoError(t, os.WriteFile(plan, []byte(planned), 0o600))

	require.NoError(t, adaptRuby(plan, nil))
	same, err := os.ReadFile(plan)
	require.NoError(t, err)
	assert.Equal(t, planned, string(same))
	require.Error(t, adaptRuby(plan, map[string]string{RubyImage: "1.8"}))
	require.NoError(t, adaptRuby(plan, map[string]string{RubyImage: "2.3"}))

	data, err := os.ReadFile(plan)
	require.NoError(t, err)
	var doc struct {
		Steps []struct {
			Name      string
			Inputs    []map[string]any
			Variables map[string]string
			Commands  []map[string]any
		}
		Deploy struct {
			Inputs    []map[string]any
			Variables map[string]string
		}
	}
	require.NoError(t, json.Unmarshal(data, &doc))
	require.Len(t, doc.Steps, 3)
	assert.Contains(t, doc.Steps[0].Inputs[0]["image"], "ruby:2.3@sha256:")
	assert.Equal(t, "/etc/apt/sources.list", doc.Steps[0].Commands[0]["path"])
	assert.Contains(t, doc.Steps[0].Commands[2]["cmd"], "nodejs")
	assert.Equal(t, "packages:apt:build", doc.Steps[1].Inputs[0]["step"])
	assert.Equal(t, map[string]string{"GEM_HOME": "/g"}, doc.Steps[1].Variables)
	assert.Contains(t, doc.Steps[2].Inputs[0]["image"], "ruby:2.3@sha256:")
	require.Len(t, doc.Deploy.Inputs, 1)
	assert.Equal(t, "install", doc.Deploy.Inputs[0]["step"])
	assert.Empty(t, doc.Deploy.Variables)
}

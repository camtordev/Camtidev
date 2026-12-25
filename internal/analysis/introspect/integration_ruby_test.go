//go:build integration

package introspect_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// HU-ANA-02: the scripts that run inside Rails are understood by the oldest Ruby where Bunji runs one: a block with a
// rescue of its own left todo-rails-angular without its rules.
func TestANA02_ScriptsOfRailsOnTheOldestRuby(t *testing.T) {
	list, problems := adapter.Introspections(adapters.Files())
	require.Empty(t, problems)
	checked := 0
	for _, a := range list {
		if a.ID != "rails" {
			continue
		}
		for _, part := range strings.Split(strings.Join(a.Introspection.Command, "\n"), "<<'RB'\n")[1:] {
			script, _, ok := strings.Cut(part, "\nRB\n")
			require.True(t, ok)
			file := filepath.Join(t.TempDir(), "script.rb")
			require.NoError(t, os.WriteFile(file, []byte(script+"\n"), 0o600))
			out, err := exec.Command("docker", "run", "--rm", "-v", file+":/script.rb:ro", "ruby:2.3", "ruby", "-c",
				"/script.rb").CombinedOutput()
			assert.NoError(t, err, string(out))
			checked++
		}
	}
	assert.Equal(t, 2, checked)
}

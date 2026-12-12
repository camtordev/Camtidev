//go:build integration

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/analysis/treesitter"
)

const sinatraAdapter = `id: sinatra
version: 1
frameworks: [sinatra]
language: ruby
queries:
  - id: routes
    file: routes.scm
    applies_to: ["*.rb"]
    facts:
      - {subject: "route:{method|upper} {uri|unquote}", predicate: route, value: "{uri|unquote}"}
`

const sinatraStack = `rules:
  - id: sinatra
    language: ruby
    framework: sinatra
    kind: backend
    priority: 50
    manifest: Gemfile
    contains: sinatra
    port: 4567
`

// T-ANA-06.1 (I): with the binary already built, an adapter added to the user folder is loaded with no
// recompilation, and F-UNK stops being "desconocido" through the stack rule that comes with it. Extracting its
// routes needs the Ruby grammar, which the binary does not have (BL-004): the loader says so.
func TestANA06_1_AdapterAddedToABuiltBinary(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bunji")
	build := exec.CommandContext(context.Background(), "go", "build", "-o", bin, ".")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	cfg := t.TempDir()
	dir := filepath.Join(cfg, "bunji", "adapters")
	for rel, content := range map[string]string{
		"sinatra/adapter.yaml": sinatraAdapter, "sinatra/routes.scm": "(call) @c\n", "stack/sinatra.yaml": sinatraStack,
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o600))
	}

	cmd := exec.CommandContext(context.Background(), bin, "adapters", "--json")
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+cfg)
	listed, err := cmd.Output()
	require.NoError(t, err)
	var rep struct {
		Adapters []struct{ ID, Origin string }
	}
	require.NoError(t, json.Unmarshal(listed, &rep))
	assert.Contains(t, rep.Adapters, struct{ ID, Origin string }{"sinatra", "user"})

	rules := adapter.LoadAll(adapters.Files(), dir)
	det, err := stack.New(rules.Files)
	require.NoError(t, err)
	fUnk := filepath.Join("..", "..", "testdata", "fixtures", "f-unk")
	stackRep, err := det.DetectStack(context.Background(), fUnk)
	require.NoError(t, err)
	assert.Equal(t, "sinatra", stackRep.Components[0].Framework)
	assert.NotEqual(t, analysis.FrameworkUnknown, stackRep.Components[0].Framework)

	_, problems := treesitter.New(rules.Adapters, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0].Reason, "ruby")
}

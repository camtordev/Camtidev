package treesitter_test

import (
	"context"
	"os"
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

const koaAdapter = `id: koa
version: 2
frameworks: [koa]
language: javascript
queries:
  - id: routes
    file: routes.scm
    applies_to: ["**/*.js"]
    facts:
      - {subject: "route:{method|upper} {uri|unquote}", predicate: route, value: "{uri|unquote}", line: call}
`

const koaQuery = `(call_expression
  function: (member_expression object: (identifier) @obj property: (property_identifier) @method)
  arguments: (arguments . (string) @uri)
  (#match? @method "^(get|post|put|delete)$")) @call
`

const koaStack = `rules:
  - id: koa
    language: javascript
    framework: koa
    kind: backend
    priority: 96
    manifest: package.json
    contains: '"koa"'
    port: 3000
`

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
}

func analyze(t *testing.T, rules adapter.Loaded, project string) (analysis.StackReport, analysis.Extraction) {
	t.Helper()
	ex, _ := treesitter.New(rules.Adapters, nil)
	det, err := stack.New(rules.Files)
	require.NoError(t, err)
	rep, err := det.DetectStack(context.Background(), project)
	require.NoError(t, err)
	got, err := ex.Extract(context.Background(), project, rep)
	require.NoError(t, err)
	return rep, got
}

// CA-ANA-06.1: an adapter put in the user folder is applied with no recompilation: the project stops being
// unknown and its routes are extracted.
func TestANA06_UserAdapterIsAppliedWithoutRecompiling(t *testing.T) {
	user := t.TempDir()
	writeTree(t, user, map[string]string{
		"koa/adapter.yaml": koaAdapter, "koa/routes.scm": koaQuery, "stack/koa.yaml": koaStack,
	})
	project := t.TempDir()
	writeTree(t, project, map[string]string{
		"package.json":  `{"dependencies":{"koa":"^2.0.0"}}`,
		"src/routes.js": "const r = require('r');\nr.get('/hello', h);\nr.post('/notes', h);\n",
	})

	before := adapter.LoadAll(adapters.Files(), "")
	repBefore, _ := analyze(t, before, project)
	assert.Equal(t, analysis.FrameworkUnknown, repBefore.Components[0].Framework)

	rep, got := analyze(t, adapter.LoadAll(adapters.Files(), user), project)
	assert.Equal(t, "koa", rep.Components[0].Framework)
	assert.True(t, has(got.Facts, "route:GET /hello", "route", "/hello"), "%v", got.Facts)
	assert.True(t, has(got.Facts, "route:POST /notes", "route", "/notes"))
}

// T-ANA-06.2: an adapter with a malformed query is reported with file and place; F-LAR is still analyzed.
func TestANA06_2_BadQueryNamesFileAndPlaceAndOthersWork(t *testing.T) {
	user := t.TempDir()
	broken := "(call_expression\n  (oops @x"
	writeTree(t, user, map[string]string{"koa/adapter.yaml": koaAdapter, "koa/routes.scm": broken})

	rules := adapter.LoadAll(adapters.Files(), user)
	ex, problems := treesitter.New(rules.Adapters, nil)

	require.Len(t, problems, 1)
	assert.Equal(t, "koa/routes.scm", problems[0].File)
	assert.Positive(t, problems[0].Line)
	assert.Contains(t, problems[0].Error(), "koa/routes.scm:")
	det, err := stack.New(rules.Files)
	require.NoError(t, err)
	rep, err := det.DetectStack(context.Background(), fixture("f-lar"))
	require.NoError(t, err)
	got, err := ex.Extract(context.Background(), fixture("f-lar"), rep)
	require.NoError(t, err)
	assert.True(t, has(got.Facts, "field:StoreCustomerRequest.email", "rule:unique", "customers,email"))
}

// A YAML error in the adapter file reports the line of the problem.
func TestANA06_YAMLErrorHasALine(t *testing.T) {
	user := t.TempDir()
	writeTree(t, user, map[string]string{"bad/adapter.yaml": "id: bad\nversion: 1\nframeworks: [x\nlanguage: php\n"})
	rules := adapter.LoadAll(adapters.Files(), user)
	require.Len(t, rules.Problems, 1)
	assert.Equal(t, "bad/adapter.yaml", rules.Problems[0].File)
	assert.Positive(t, rules.Problems[0].Line)
	assert.Len(t, rules.Adapters, 3, "the embedded adapters still load")
}

// T-ANA-06.3: every adapter declares its version and the frameworks it covers, and where it comes from.
func TestANA06_3_AdaptersDeclareVersionAndFrameworks(t *testing.T) {
	user := t.TempDir()
	writeTree(t, user, map[string]string{"koa/adapter.yaml": koaAdapter, "koa/routes.scm": koaQuery})
	byID := map[string]adapter.Adapter{}
	for _, a := range adapter.LoadAll(adapters.Files(), user).Adapters {
		assert.Positive(t, a.Version, a.ID)
		assert.NotEmpty(t, a.Frameworks, a.ID)
		byID[a.ID] = a
	}
	assert.Equal(t, adapter.OriginEmbedded, byID["laravel"].Origin)
	assert.Equal(t, adapter.OriginUser, byID["koa"].Origin)
	assert.Equal(t, []string{"koa"}, byID["koa"].Frameworks)
	assert.Equal(t, 2, byID["koa"].Version)
}

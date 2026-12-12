package treesitter_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/analysis/treesitter"
	"github.com/camtordev/bunji/internal/model"
)

func fixture(name string) string {
	return filepath.Join("..", "..", "..", "testdata", "fixtures", name)
}

func extract(t *testing.T, dir string) analysis.Extraction {
	t.Helper()
	list, problems := adapter.Load(adapters.Files())
	require.Empty(t, problems)
	ex, compileProblems := treesitter.New(list, nil)
	require.Empty(t, compileProblems)
	detector, err := stack.NewEmbedded()
	require.NoError(t, err)
	rep, err := detector.DetectStack(context.Background(), dir)
	require.NoError(t, err)
	got, err := ex.Extract(context.Background(), dir, rep)
	require.NoError(t, err)
	return got
}

func has(facts []analysis.Fact, subject, predicate, value string) bool {
	for _, f := range facts {
		if f.Subject == subject && f.Predicate == predicate && f.Value == value {
			return true
		}
	}
	return false
}

// TestANA04_1a_LaravelRulesAndRoutes covers T-ANA-04.1a (CA-ANA-04.1): the FormRequest rules and the routes of
// F-LAR are facts of the static source.
func TestANA04_1a_LaravelRulesAndRoutes(t *testing.T) {
	got := extract(t, fixture("f-lar"))

	for _, p := range []string{"rule:required", "rule:email", "rule:unique"} {
		assert.True(t, has(got.Facts, "field:StoreCustomerRequest.email", p, valueOf(p)), p)
	}
	assert.True(t, has(got.Facts, "field:StoreCustomerRequest.email", "rule:unique", "customers,email"))
	assert.True(t, has(got.Facts, "field:UpdateCustomerRequest.email", "rule:unique", "customers,email"),
		"Rule::unique is read like the string form")
	assert.True(t, has(got.Facts, "field:StoreCustomerRequest.name", "rule:max", "255"))
	assert.True(t, has(got.Facts, "field:StoreCustomerRequest.email", "required", "true"))
	assert.True(t, has(got.Facts, "route:POST /customers", "route", "CustomerController@store"))
	assert.True(t, has(got.Facts, "route:GET /dashboard", "route", "DashboardController"), "invokable controller")
	assert.True(t, has(got.Facts, "route:GET /users", "route.middleware", "role:admin"))
	for _, f := range got.Facts {
		assert.Equal(t, model.OriginStatic, f.Origin)
		assert.NotContains(t, f.Value, "class", f.Subject)
	}
}

func valueOf(predicate string) string {
	if predicate == "rule:unique" {
		return "customers,email"
	}
	return ""
}

// TestANA04_1b_SpringValidationAndReactForm covers T-ANA-04.1b (CA-ANA-04.1): Bean Validation annotations and
// routes of Spring, and the required attribute of the React forms of F-RS.
func TestANA04_1b_SpringValidationAndReactForm(t *testing.T) {
	got := extract(t, fixture("f-rs"))

	assert.True(t, has(got.Facts, "field:Customer.name", "rule:required", ""))
	assert.True(t, has(got.Facts, "field:Customer.name", "rule:maxLength", "100"))
	assert.True(t, has(got.Facts, "field:Customer.email", "rule:email", ""))
	assert.True(t, has(got.Facts, "field:Customer.email", "required", "true"))
	assert.True(t, has(got.Facts, "route:POST /api/customers", "route", "ApiController@create"))
	assert.True(t, has(got.Facts, "route:GET /api/health", "route", "ApiController@health"))
	assert.True(t, has(got.Facts, "field:Login.email", "required", "true"), "the required attribute of the form")
	assert.True(t, has(got.Facts, "field:Login.password", "required", "true"))
	assert.True(t, has(got.Facts, "field:Login.email", "type", "email"))
	assert.True(t, has(got.Facts, "field:Customers.email", "rule:email", ""))
}

// TestANA04_2_EveryFactPointsToAFileAndLine covers T-ANA-04.2 (CA-ANA-04.2): the evidence of each fact is an
// existing line of an existing file, with the hash of that file.
func TestANA04_2_EveryFactPointsToAFileAndLine(t *testing.T) {
	for _, name := range []string{"f-lar", "f-rs"} {
		root := fixture(name)
		got := extract(t, root)
		require.NotEmpty(t, got.Facts, name)
		for _, f := range got.Facts {
			require.Len(t, f.Evidence, 1, f.Subject)
			ev := f.Evidence[0]
			assert.Equal(t, model.EvidenceCode, ev.Kind)
			rel, lineText, ok := strings.Cut(ev.Ref, ":")
			require.True(t, ok, ev.Ref)
			line, err := strconv.Atoi(lineText)
			require.NoError(t, err)
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			require.NoError(t, err, "%s: %s", name, ev.Ref)
			assert.LessOrEqual(t, line, strings.Count(string(data), "\n")+1, ev.Ref)
			assert.GreaterOrEqual(t, line, 1)
			assert.NotEmpty(t, ev.Hash)
			assert.NotEmpty(t, ev.Excerpt, ev.Ref)
		}
	}
}

// TestANA04_3_UnparseableFileIsReportedAndTheRestContinues covers T-ANA-04.3 (CA-ANA-04.3).
func TestANA04_3_UnparseableFileIsReportedAndTheRestContinues(t *testing.T) {
	clean := extract(t, fixture("f-lar"))
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture("f-lar"))))
	broken := filepath.Join(root, "app", "Http", "Requests", "BrokenRequest.php")
	require.NoError(t, os.WriteFile(broken, []byte("<?php\nclass BrokenRequest extends {{ rules( [ 'x' => \n"), 0o600))

	got := extract(t, root)

	require.Len(t, got.Unparsed, 1)
	assert.Equal(t, "app/Http/Requests/BrokenRequest.php", got.Unparsed[0].File)
	assert.Contains(t, got.Unparsed[0].Reason, "syntax error")
	assert.Equal(t, clean.Facts, got.Facts, "every other fact is still there")
}

// TestANA04_AdaptersAreData checks that an adapter written as data extracts facts without Go code: the
// adapter of the test names a framework, a query and a template.
func TestANA04_AdaptersAreData(t *testing.T) {
	files := fstest.MapFS{
		"demo/adapter.yaml": {Data: []byte(`id: demo
version: 1
frameworks: [laravel]
language: php
queries:
  - id: q
    file: q.scm
    applies_to: ["routes/**/*.php"]
    facts:
      - {subject: "route:{m|upper} {u}", predicate: demo, value: "{m|map:verbs}", line: r}
`)},
		"demo/q.scm": {Data: []byte("(scoped_call_expression name: (name) @m arguments: (arguments " +
			"(argument (string (string_content) @u)))) @r")},
	}
	list, problems := adapter.Load(files)
	require.Empty(t, problems)
	ex, compile := treesitter.New(list, nil)
	require.Empty(t, compile)
	detector, err := stack.NewEmbedded()
	require.NoError(t, err)
	rep, err := detector.DetectStack(context.Background(), fixture("f-lar"))
	require.NoError(t, err)

	got, err := ex.Extract(context.Background(), fixture("f-lar"), rep)

	require.NoError(t, err)
	assert.True(t, has(got.Facts, "route:GET /login", "demo", "get"), "an unmapped name keeps its value")
}

// TestANA04_QueryErrorsLeaveTheAdapterOut checks that a malformed query does not stop the others.
func TestANA04_QueryErrorsLeaveTheAdapterOut(t *testing.T) {
	good, _ := adapter.Load(adapters.Files())
	bad := adapter.Adapter{ID: "bad", Version: 1, Frameworks: []string{"laravel"}, Language: "php",
		Queries: []adapter.Query{{ID: "q", File: "q.scm", Source: "(unclosed", AppliesTo: []string{"*.php"},
			Facts: []adapter.Fact{{Subject: "s", Predicate: "p"}}}}}

	ex, problems := treesitter.New(append(good, bad), nil)

	require.Len(t, problems, 1)
	assert.Equal(t, "bad/q.scm", problems[0].File)
	require.NotNil(t, ex)
}

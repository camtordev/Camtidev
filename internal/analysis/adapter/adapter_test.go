package adapter_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// TestLoad_EmbeddedAdaptersLoad checks the adapters shipped in the binary: laravel, react and spring, each with
// the source of its queries.
func TestLoad_EmbeddedAdaptersLoad(t *testing.T) {
	list, problems := adapter.Load(adapters.Files())

	require.Empty(t, problems)
	var ids []string
	for _, a := range list {
		ids = append(ids, a.ID)
		for _, q := range a.Queries {
			assert.NotEmpty(t, q.Source, "%s/%s", a.ID, q.File)
		}
	}
	assert.Equal(t, []string{"laravel", "react", "spring"}, ids)
}

// TestLoad_BrokenAdapterIsReportedAndTheOthersLoad covers the loading rule of CA-ANA-06.2.
func TestLoad_BrokenAdapterIsReportedAndTheOthersLoad(t *testing.T) {
	ok := "id: good\nversion: 1\nframeworks: [x]\nlanguage: php\nqueries:\n" +
		"  - {id: q, file: q.scm, applies_to: [\"*.php\"], facts: [{subject: s, predicate: p, value: v}]}\n"
	files := fstest.MapFS{
		"good/adapter.yaml":      {Data: []byte(ok)},
		"good/q.scm":             {Data: []byte("(name) @n")},
		"unknown/adapter.yaml":   {Data: []byte("id: unknown\nversion: 1\nframeworks: [x]\nlanguage: php\nbogus: 1\n")},
		"noid/adapter.yaml":      {Data: []byte("version: 1\nframeworks: [x]\nlanguage: php\n")},
		"wrongname/adapter.yaml": {Data: []byte("id: other\nversion: 1\nframeworks: [x]\nlanguage: php\n")},
		"nofile/adapter.yaml": {Data: []byte("id: nofile\nversion: 1\nframeworks: [x]\nlanguage: php\nqueries:\n" +
			"  - {id: q, file: missing.scm, applies_to: [\"*.php\"], facts: [{subject: s, predicate: p}]}\n")},
		"stack/php.yaml": {Data: []byte("rules: []\n")},
	}

	list, problems := adapter.Load(files)

	require.Len(t, list, 1)
	assert.Equal(t, "good", list[0].ID)
	var broken []string
	for _, p := range problems {
		broken = append(broken, p.File)
		assert.NotEmpty(t, p.Reason)
	}
	assert.ElementsMatch(t, []string{"unknown/adapter.yaml", "noid/adapter.yaml", "wrongname/adapter.yaml",
		"nofile/missing.scm"}, broken)
}

// TestLoad_IncompleteContextIsReported checks that a scope, a region or a variant with a missing part does not load.
func TestLoad_IncompleteContextIsReported(t *testing.T) {
	cases := map[string]string{
		"scope: {from: n, type: a, field: b, path: [{type: a, field: b}]}": "not both",
		"scope: {from: n, path: [{type: a}]}":                              "at every level",
		"within: {file: q.scm, node: n}":                                   "within needs",
		"within: {file: none.scm, region: r, node: n}":                     "none.scm",
		"variant: {by: n, of: x}":                                          "variant needs",
	}
	for part, reason := range cases {
		files := fstest.MapFS{
			"a/adapter.yaml": {Data: []byte("id: a\nversion: 1\nframeworks: [x]\nlanguage: php\nqueries:\n" +
				"  - {id: q, file: q.scm, applies_to: [\"*.php\"], facts: [{subject: s}], " + part + "}\n")},
			"a/q.scm": {Data: []byte("(name) @n")},
		}

		_, problems := adapter.Load(files)

		require.Len(t, problems, 1, part)
		assert.Contains(t, problems[0].Error(), reason)
	}
}

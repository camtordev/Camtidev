package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// verifyFileLengths fails tb once per file of the tree at root that breaks
// the length rule.
func verifyFileLengths(tb testing.TB, root string) {
	tb.Helper()
	files, err := CollectFiles(os.DirFS(root))
	if err != nil {
		tb.Fatalf("collect files: %v", err)
		return
	}
	for _, f := range CheckFileLengths(files) {
		tb.Errorf("%s", f)
	}
}

// verifyDependencies fails tb once per dependency rule violation of the module
// at root, listed with the given build tags.
func verifyDependencies(tb testing.TB, root, tags string) Graph {
	tb.Helper()
	graph, err := LoadGraph(tb.Context(), root, tags)
	if err != nil {
		tb.Fatalf("load graph: %v", err)
		return Graph{}
	}
	for _, f := range CheckDependencies(graph) {
		tb.Errorf("%s", f)
	}
	return graph
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := ModuleRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRepositoryFileLengths(t *testing.T) {
	verifyFileLengths(t, repoRoot(t))
}

func TestRepositoryDependencies(t *testing.T) {
	root := repoRoot(t)
	// ee/ is behind the ee build tag and test helpers may be behind the test
	// tags, so the graph is also checked with every tag the repository uses.
	tests := []struct {
		name string
		tags string
	}{
		{"default-tags", ""},
		{"all-tags", "ee,integration,acceptance,eval"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graph := verifyDependencies(t, root, tt.tags)
			if !containsPackage(graph, graph.Module+"/internal/archtest") {
				t.Fatalf("graph of %s does not list internal/archtest: %v", graph.Module, graph.Packages)
			}
		})
	}
}

func containsPackage(g Graph, path string) bool {
	for _, p := range g.Packages {
		if p.ImportPath == path {
			return true
		}
	}
	return false
}

// TestLoadGraphFeedsTheRules proves end to end, on a throwaway module, that a
// violation present in real Go sources makes the repository check fail.
func TestLoadGraphFeedsTheRules(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":                       "module example.com/m\n\ngo 1.26\n",
		"internal/llm/llm.go":          "package llm\n",
		"internal/seed/seed.go":        "package seed\n",
		"internal/model/model.go":      "package model\n\nimport _ \"example.com/m/internal/llm\"\n",
		"internal/model/ee_on.go":      "//go:build ee\n\npackage model\n\nimport _ \"example.com/m/ee/tenancy\"\n",
		"internal/replica/replica.go":  "package replica\n\nimport _ \"example.com/m/internal/seed\"\n",
		"ee/tenancy/tenancy.go":        "//go:build ee\n\npackage tenancy\n",
		"cmd/camtidev-replica/main.go": replicaMain,
	})
	tests := []struct {
		name string
		tags string
		want []string
	}{
		{"default-tags", "", []string{RuleModelIsolation, RuleReplicaDeps}},
		{"ee-tag", "ee", []string{RuleEEImports, RuleModelIsolation, RuleReplicaDeps, RuleReplicaDeps}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &recorder{TB: t}
			verifyDependencies(rec, root, tt.tags)
			if len(rec.failures) != len(tt.want) {
				t.Fatalf("failures = %q, want rules %v", rec.failures, tt.want)
			}
			for i, rule := range tt.want {
				if !strings.HasPrefix(rec.failures[i], rule+": ") {
					t.Errorf("failure %d = %q, want rule %s", i, rec.failures[i], rule)
				}
			}
		})
	}
}

const replicaMain = `package main

import (
	_ "example.com/m/internal/model"
	_ "example.com/m/internal/replica"
)

func main() {}
`

func TestModuleRoot(t *testing.T) {
	root := repoRoot(t)
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("ModuleRoot(.) = %s without go.mod: %v", root, err)
	}
	module, err := ModulePath(root)
	if err != nil || module != "github.com/camtordev/camtidev" {
		t.Fatalf("ModulePath = %q, %v; want github.com/camtordev/camtidev", module, err)
	}
	if _, err := ModulePath(t.TempDir()); err == nil {
		t.Fatal("ModulePath on a directory without go.mod returned no error")
	}
}

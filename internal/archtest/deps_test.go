package archtest

import (
	"strings"
	"testing"
)

const testModule = "example.com/m"

// pkg builds a package of testModule whose transitive deps equal its imports.
func pkg(path string, imports ...string) Package {
	return Package{ImportPath: testModule + "/" + path, Imports: modPaths(imports), Deps: modPaths(imports)}
}

// modPaths prefixes every module-relative path with testModule; paths that
// start with "std:" are kept as standard or third-party import paths.
func modPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if ext, found := strings.CutPrefix(p, "std:"); found {
			out = append(out, ext)
			continue
		}
		out = append(out, testModule+"/"+p)
	}
	return out
}

type wantFinding struct {
	rule     string
	subject  string
	mentions string
}

type depCase struct {
	name     string
	packages []Package
	want     []wantFinding
}

// replicaDepsCases proves RuleReplicaDeps.
func replicaDepsCases() []depCase {
	transitive := pkg("cmd/camtidev-replica", "internal/replica")
	transitive.Deps = modPaths([]string{"internal/replica", "internal/pack", "std:fmt"})
	return []depCase{
		{
			name: "replica-deps/allowed-modules-pass",
			packages: []Package{pkg("cmd/camtidev-replica", "internal/replica", "internal/agent", "internal/model",
				"internal/llm/anthropic", "internal/telemetry", "internal/config", "internal/dbclone",
				"internal/manifest", "internal/i18n", "cmd/camtidev-replica/server", "std:net/http",
				"std:github.com/spf13/cobra")},
		},
		{
			name:     "replica-deps/direct-seed-fails",
			packages: []Package{pkg("cmd/camtidev-replica", "internal/replica", "internal/seed")},
			want:     []wantFinding{{RuleReplicaDeps, "cmd/camtidev-replica", "internal/seed"}},
		},
		{
			name:     "replica-deps/transitive-pack-through-replica-fails",
			packages: []Package{transitive},
			want:     []wantFinding{{RuleReplicaDeps, "cmd/camtidev-replica", "internal/pack"}},
		},
		{
			name:     "replica-deps/sub-package-of-the-binary-is-checked",
			packages: []Package{pkg("cmd/camtidev-replica/server", "internal/seed/template")},
			want:     []wantFinding{{RuleReplicaDeps, "cmd/camtidev-replica/server", "internal/seed/template"}},
		},
		{
			name:     "replica-deps/non-allowed-module-packages-fail",
			packages: []Package{pkg("cmd/camtidev-replica", "internal/pipeline", "internal/archtest", "cmd/camtidev")},
			want: []wantFinding{
				{RuleReplicaDeps, "cmd/camtidev-replica", "cmd/camtidev,"},
				{RuleReplicaDeps, "cmd/camtidev-replica", "internal/archtest"},
				{RuleReplicaDeps, "cmd/camtidev-replica", "internal/pipeline"},
			},
		},
		{
			name:     "replica-deps/generation-cli-is-not-restricted",
			packages: []Package{pkg("cmd/camtidev", "internal/seed", "internal/pack", "internal/pipeline")},
		},
	}
}

// eeImportsCases proves RuleEEImports.
func eeImportsCases() []depCase {
	return []depCase{
		{
			name:     "ee-imports/core-package-importing-ee-fails",
			packages: []Package{pkg("internal/cli", "ee/tenancy")},
			want:     []wantFinding{{RuleEEImports, "internal/cli", "ee/tenancy"}},
		},
		{
			name:     "ee-imports/binary-importing-ee-root-fails",
			packages: []Package{pkg("cmd/camtidev", "ee")},
			want:     []wantFinding{{RuleEEImports, "cmd/camtidev", testModule + "/ee from"}},
		},
		{
			name:     "ee-imports/ee-importing-ee-and-core-passes",
			packages: []Package{pkg("ee/tenancy", "ee/billing", "internal/model")},
		},
		{
			name:     "ee-imports/similar-prefix-is-not-ee",
			packages: []Package{pkg("internal/cli", "eecompat")},
		},
	}
}

// isolationCases proves RuleModelIsolation and RuleSharedIsolation.
func isolationCases() []depCase {
	return []depCase{
		{
			name:     "model-isolation/importing-llm-fails",
			packages: []Package{pkg("internal/model", "internal/llm")},
			want:     []wantFinding{{RuleModelIsolation, "internal/model", "domain module llm"}},
		},
		{
			name:     "model-isolation/sub-package-importing-telemetry-sub-package-fails",
			packages: []Package{pkg("internal/model/store", "internal/telemetry/usage")},
			want:     []wantFinding{{RuleModelIsolation, "internal/model/store", "domain module telemetry"}},
		},
		{
			name:     "model-isolation/own-sub-packages-and-external-pass",
			packages: []Package{pkg("internal/model/query", "internal/model", "std:encoding/json")},
		},
		{
			name:     "shared-isolation/manifest-may-import-model",
			packages: []Package{pkg("internal/manifest", "internal/model", "internal/manifest/hash")},
		},
		{
			name:     "shared-isolation/manifest-importing-llm-fails",
			packages: []Package{pkg("internal/manifest", "internal/model", "internal/llm")},
			want:     []wantFinding{{RuleSharedIsolation, "internal/manifest", "domain module llm"}},
		},
		{
			name:     "shared-isolation/dbclone-importing-model-fails",
			packages: []Package{pkg("internal/dbclone", "internal/model")},
			want:     []wantFinding{{RuleSharedIsolation, "internal/dbclone", "domain module model"}},
		},
		{
			name:     "shared-isolation/i18n-importing-config-fails",
			packages: []Package{pkg("internal/i18n", "internal/config")},
			want:     []wantFinding{{RuleSharedIsolation, "internal/i18n", "domain module config"}},
		},
		{
			name:     "isolation/other-modules-are-unrestricted",
			packages: []Package{pkg("internal/agent", "internal/model", "internal/llm", "internal/telemetry")},
		},
	}
}

// The specification gives no test IDs to the dependency rules, so the cases
// are named after the rule they prove.
func TestCheckDependencies(t *testing.T) {
	var tests []depCase
	tests = append(tests, replicaDepsCases()...)
	tests = append(tests, eeImportsCases()...)
	tests = append(tests, isolationCases()...)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckDependencies(Graph{Module: testModule, Packages: tt.packages})
			assertFindings(t, got, tt.want)
		})
	}
}

func assertFindings(t *testing.T, got []Finding, want []wantFinding) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d findings %v, want %d %v", len(got), got, len(want), want)
	}
	for i, w := range want {
		f := got[i]
		if f.Rule != w.rule || f.Subject != testModule+"/"+w.subject || !strings.Contains(f.Detail, w.mentions) {
			t.Errorf("finding %d = %q, want rule %s, subject %s, mentioning %q", i, f, w.rule, w.subject, w.mentions)
		}
	}
}

func TestDomainModule(t *testing.T) {
	tests := []struct {
		path   string
		want   string
		wantOK bool
	}{
		{testModule + "/internal/llm", "llm", true},
		{testModule + "/internal/llm/anthropic", "llm", true},
		{testModule + "/internal/archtest", "archtest", false},
		{testModule + "/internal/unknown", "unknown", false},
		{testModule + "/cmd/camtidev", "", false},
		{"other.example/internal/llm", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, ok := domainModule(testModule, tt.path)
			if ok != tt.wantOK || (ok && got != tt.want) {
				t.Errorf("domainModule(%q) = %q, %v; want %q, %v", tt.path, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

package regen

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// StageName is the pipeline stage that plans the regeneration, before the exploration.
const StageName = "regen"

// Names of the artifacts of the regen stage.
const (
	// PlanFileName is regen/plan.json.
	PlanFileName = "plan.json"
	// PreviousDirName is regen/previous, a copy of the model of the previous analysis; empty when there is none.
	PreviousDirName = "previous"
)

// PlanFormatVersion is the format version of plan.json.
const PlanFormatVersion = 1

// Reasons for a full regeneration.
const (
	// ReasonNoPrevious: the repository has no earlier analysis with a model.
	ReasonNoPrevious = "no_previous"
	// ReasonForced: generate --force (CA-REG-01.2).
	ReasonForced = "forced"
	// ReasonGlobal: a dependency, migration or global configuration changed (CA-REG-02.3).
	ReasonGlobal = "global_change"
	// ReasonUnmapped: a changed file is not evidence of any screen (CA-REG-02.4).
	ReasonUnmapped = "unmapped_change"
	// ReasonNoDiff: the changed files could not be listed, for example in a remote repository.
	ReasonNoDiff = "no_diff"
)

// PlanArtifact is regen/plan.json.
func PlanArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: PlanFileName, FormatVersion: PlanFormatVersion}
}

// PreviousArtifact is regen/previous.
func PreviousArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: PreviousDirName, FormatVersion: 1}
}

// Plan says what a regeneration processes again.
type Plan struct {
	FormatVersion int `json:"formatVersion"`
	// Full means everything is analyzed and explored again.
	Full bool `json:"full"`
	// Reason is why the regeneration is full: one of the Reason* constants.
	Reason string `json:"reason,omitempty"`
	// File is the changed file that made it full.
	File string `json:"file,omitempty"`
	// Previous is the analysis key of the previous analysis.
	Previous string `json:"previous,omitempty"`
	// Changed are the files changed since the previous analysis.
	Changed []string `json:"changed,omitempty"`
	// Affected are the IDs of the screens explored again: the ones the changed files back and the ones
	// linked to them by a transition (CA-REG-02.2). The rest are copied from the previous model.
	Affected []string `json:"affected,omitempty"`
	// Routes are the route patterns of the affected screens.
	Routes []string `json:"routes,omitempty"`
}

// Partial reports whether only some screens are explored again.
func (p Plan) Partial() bool { return !p.Full }

// FullPlan returns a full plan with its reason.
func FullPlan(reason string) Plan {
	return Plan{FormatVersion: PlanFormatVersion, Full: true, Reason: reason}
}

// Affect classifies the files changed since prev and returns the plan (CA-REG-02.1, 02.3, 02.4).
func Affect(changed []string, prev *model.Model) Plan {
	p := Plan{FormatVersion: PlanFormatVersion, Changed: slices.Sorted(slices.Values(changed))}
	owners := ownersByFile(prev)
	seen := map[string]bool{}
	for _, f := range p.Changed {
		switch {
		case ignored(f):
			continue
		case Global(f):
			return fullFor(p, ReasonGlobal, f)
		case len(owners[f]) == 0:
			return fullFor(p, ReasonUnmapped, f)
		}
		for _, s := range owners[f] {
			seen[s] = true
		}
	}
	for _, s := range dependents(prev, seen) {
		seen[s] = true
	}
	routes := map[string]string{}
	for _, s := range prev.Screens {
		routes[s.ID] = s.Route
	}
	for id := range seen {
		p.Affected = append(p.Affected, id)
		if r, ok := routes[id]; ok && !slices.Contains(p.Routes, r) {
			p.Routes = append(p.Routes, r)
		}
	}
	slices.Sort(p.Affected)
	slices.Sort(p.Routes)
	return p
}

func fullFor(p Plan, reason, file string) Plan {
	p.Full, p.Reason, p.File = true, reason, file
	return p
}

// ignored are the files a regeneration never processes: the review decisions are reapplied on every run.
func ignored(f string) bool { return f == ".bunji/review.yml" }

// globalNames are the dependency manifests, lockfiles and build files of the supported stacks.
var globalNames = []string{
	"composer.json", "composer.lock", "package.json", "package-lock.json", "yarn.lock", "pnpm-lock.yaml",
	"bun.lockb", "go.mod", "go.sum", "pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle",
	"settings.gradle.kts", "gradle.properties", "requirements.txt", "pyproject.toml", "poetry.lock", "Pipfile",
	"Pipfile.lock", "Gemfile", "Gemfile.lock", "Cargo.toml", "Cargo.lock", ".env", ".env.example", "env.example",
	"env.sample", "example.env", "sample.env", "Dockerfile",
	"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml", "railpack.json", "Procfile",
	"nixpacks.toml", "application.properties", "application.yml", "application.yaml", "settings.py",
	"artisan", "tsconfig.json",
}

// globalPrefixes are base-name prefixes of framework configuration files, e.g. vite.config.ts.
var globalPrefixes = []string{"vite.config.", "next.config.", "nuxt.config.", "webpack.config.", "angular.json"}

// Global reports whether a change to f affects the whole system: dependencies, migrations or global
// configuration of the framework, the config.yml of Bunji and the recipe (CA-REG-02.3).
func Global(f string) bool {
	base := path.Base(f)
	if slices.Contains(globalNames, base) {
		return true
	}
	for _, p := range globalPrefixes {
		if strings.HasPrefix(base, p) {
			return true
		}
	}
	parts := strings.Split(path.Dir(f), "/")
	for i, dir := range parts {
		switch {
		case dir == "migrations" || dir == "migration":
			return true
		case dir == "migrate" && i > 0 && parts[i-1] == "db":
			return true
		}
	}
	switch {
	case strings.HasPrefix(f, ".bunji/"):
		return true
	case strings.HasPrefix(f, "config/"), strings.HasPrefix(f, "bootstrap/"):
		return true
	}
	return false
}

// ownersByFile maps each source file cited by the evidence of a fact to the screens that own the subject
// of the fact.
func ownersByFile(m *model.Model) map[string][]string {
	files := map[string]string{}
	for _, ev := range m.Evidence {
		switch ev.Kind {
		case model.EvidenceCode, model.EvidenceOpenAPI, model.EvidenceLLM:
			files[ev.ID] = fileOf(ev.Ref)
		default:
		}
	}
	screenOf := newOwners(m)
	out := map[string][]string{}
	for _, f := range m.Facts {
		scr := screenOf.screen(f.Subject)
		if scr == "" {
			continue
		}
		for _, ev := range f.Evidence {
			file, ok := files[ev]
			if ok && !slices.Contains(out[file], scr) {
				out[file] = append(out[file], scr)
			}
		}
	}
	return out
}

// fileOf returns the path of a "path:line" reference.
func fileOf(ref string) string {
	if i := strings.LastIndexByte(ref, ':'); i > 0 {
		return ref[:i]
	}
	return ref
}

// dependents returns the screens linked by a transition, in either direction, to the screens in set.
func dependents(m *model.Model, set map[string]bool) []string {
	o := newOwners(m)
	var out []string
	for _, t := range m.Transitions {
		from, to := o.screen(t.From), o.screen(t.To)
		switch {
		case set[from] && to != "" && !set[to]:
			out = append(out, to)
		case set[to] && from != "" && !set[from]:
			out = append(out, from)
		}
	}
	slices.SortFunc(out, cmp.Compare)
	return slices.Compact(out)
}

// WritePlan writes plan.json.
func WritePlan(file string, p Plan) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("regen: encode plan: %w", err)
	}
	if err := os.WriteFile(file, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("regen: write plan: %w", err)
	}
	return nil
}

// ReadPlan reads plan.json.
func ReadPlan(file string) (Plan, error) {
	var p Plan
	data, err := os.ReadFile(file)
	if err != nil {
		return p, fmt.Errorf("regen: read plan: %w", err)
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("regen: decode plan: %w", err)
	}
	return p, nil
}

package archtest

import (
	"sort"
	"strings"
)

// Package is one node of the package graph, with the fields reported by
// `go list -json`.
type Package struct {
	// ImportPath is the package import path.
	ImportPath string
	// Imports are the direct imports of the package's non-test files.
	Imports []string
	// Deps is the transitive closure of Imports.
	Deps []string
}

// Graph is the package graph of one Go module.
type Graph struct {
	// Module is the module path, for example github.com/camtordev/camtidev.
	Module string
	// Packages are the packages that belong to the module.
	Packages []Package
}

// CheckDependencies returns every violation of the dependency rules in g,
// sorted by rule, subject and detail. An empty result means the graph complies.
func CheckDependencies(g Graph) []Finding {
	var findings []Finding
	for _, p := range g.Packages {
		findings = append(findings, checkReplicaDeps(g.Module, p)...)
		findings = append(findings, checkEEImports(g.Module, p)...)
		findings = append(findings, checkIsolation(g.Module, p)...)
	}
	sortFindings(findings)
	return findings
}

// checkReplicaDeps applies RuleReplicaDeps over the transitive dependencies,
// so a forbidden module reached through an allowed one is also reported.
func checkReplicaDeps(module string, p Package) []Finding {
	replica := module + "/cmd/camtidev-replica"
	if !isUnder(p.ImportPath, replica) {
		return nil
	}
	var findings []Finding
	for _, dep := range unique(p.Imports, p.Deps) {
		if !isUnder(dep, module) || isUnder(dep, replica) {
			continue
		}
		name, ok := domainModule(module, dep)
		if ok && replicaMayUse(name) {
			continue
		}
		findings = append(findings, Finding{
			Rule:    RuleReplicaDeps,
			Subject: p.ImportPath,
			Detail: "depends on " + dep + ", outside replica, agent, model, llm, telemetry, config, " +
				"dbclone, manifest and i18n",
		})
	}
	return findings
}

// checkEEImports applies RuleEEImports over direct imports; an indirect import
// is reported on the package that imports ee/ directly.
func checkEEImports(module string, p Package) []Finding {
	ee := module + "/ee"
	if isUnder(p.ImportPath, ee) {
		return nil
	}
	var findings []Finding
	for _, imp := range p.Imports {
		if isUnder(imp, ee) {
			findings = append(findings, Finding{
				Rule:    RuleEEImports,
				Subject: p.ImportPath,
				Detail:  "imports " + imp + " from outside ee/",
			})
		}
	}
	return findings
}

// checkIsolation applies RuleModelIsolation and RuleSharedIsolation over
// direct imports.
func checkIsolation(module string, p Package) []Finding {
	from, ok := domainModule(module, p.ImportPath)
	if !ok {
		return nil
	}
	rule, isolated := isolationRule(from)
	if !isolated {
		return nil
	}
	var findings []Finding
	for _, imp := range p.Imports {
		to, isDomain := domainModule(module, imp)
		if !isDomain || isolatedMayImport(from, to) {
			continue
		}
		findings = append(findings, Finding{
			Rule:    rule,
			Subject: p.ImportPath,
			Detail:  "imports domain module " + to + " (" + imp + ")",
		})
	}
	return findings
}

// domainModule returns the domain module that owns importPath. Sub-packages
// belong to their module: internal/llm/anthropic belongs to llm.
func domainModule(module, importPath string) (string, bool) {
	rest, found := strings.CutPrefix(importPath, module+"/internal/")
	if !found {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "/")
	return name, isDomainModule(name)
}

// isDomainModule reports whether name is one of the internal/<name> modules
// of the architecture tree. archtest is tooling, not a domain module.
func isDomainModule(name string) bool {
	switch name {
	case "cli", "config", "ingest", "analysis", "execution", "seed", "simulators", "explore", "model",
		"review", "pack", "replica", "agent", "regen", "pipeline", "llm", "telemetry", "dbclone",
		"manifest", "i18n":
		return true
	default:
		return false
	}
}

// replicaMayUse reports whether cmd/camtidev-replica may depend on module name.
func replicaMayUse(name string) bool {
	switch name {
	case "replica", "agent", "model", "llm", "telemetry", "config", "dbclone", "manifest", "i18n":
		return true
	default:
		return false
	}
}

// isolationRule returns the rule that restricts the imports of module name,
// or false when the module has no isolation rule.
func isolationRule(name string) (string, bool) {
	switch name {
	case "model":
		return RuleModelIsolation, true
	case "dbclone", "manifest", "i18n":
		return RuleSharedIsolation, true
	default:
		return "", false
	}
}

// isolatedMayImport reports whether isolated module from may import domain
// module to: only itself, plus model from manifest.
func isolatedMayImport(from, to string) bool {
	return from == to || (from == "manifest" && to == "model")
}

// isUnder reports whether path is base or one of its sub-packages.
func isUnder(path, base string) bool {
	return path == base || strings.HasPrefix(path, base+"/")
}

// unique returns the sorted union of the given lists without duplicates.
func unique(lists ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range lists {
		for _, item := range list {
			if !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
	}
	sort.Strings(out)
	return out
}

// sortFindings orders findings by rule, subject and detail.
func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		if a.Subject != b.Subject {
			return a.Subject < b.Subject
		}
		return a.Detail < b.Detail
	})
}

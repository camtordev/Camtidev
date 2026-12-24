package stack

import (
	"path"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// databaseEngines applies the database signals to every file; the evidence of an engine is the first file, in
// path order, that shows it. A project with the drivers of two SQL engines uses the one of its configuration. The code
// of a Python project decides only what its other files leave open.
func (d *Detector) databaseEngines(s *scan, components []analysis.Component) []analysis.Database {
	var out []analysis.Database
	configured := map[string]bool{}
	for _, engine := range d.rules.databases {
		file, ok := engine.evidence(s, false)
		if !ok {
			continue
		}
		out = append(out, analysis.Database{Engine: engine.engine, Evidence: file})
		if _, ok := engine.evidence(s, true); ok && engine.engine != mongoDB {
			configured[engine.engine] = true
		}
	}
	if len(configured) == 0 && slices.ContainsFunc(components, isPython) {
		out = d.withPythonDatabases(s, out)
	}
	if len(configured) == 0 && slices.ContainsFunc(components, isPlainPHP) {
		if code := d.phpDatabases(s); len(code) > 0 {
			out = code
		}
	}
	if slices.ContainsFunc(components, isRuby) {
		out = s.withRailsDatabase(out)
	} else if len(configured) > 0 {
		out = slices.DeleteFunc(out, func(db analysis.Database) bool {
			return db.Engine != mongoDB && !configured[db.Engine]
		})
	}
	slices.SortFunc(out, func(a, b analysis.Database) int { return strings.Compare(a.Engine, b.Engine) })
	return out
}

// mongoDB is the engine that a project uses beside a SQL one.
const mongoDB = "mongodb"

// evidence returns the first file that shows the engine; with config, only the ones that choose it count.
func (e dbEngine) evidence(s *scan, config bool) (string, bool) {
	for _, rel := range s.files {
		if strings.Contains("/"+rel, "/src/test/") {
			continue // the tests of Java use a database of their own
		}
		base := path.Base(rel)
		if analysis.IsEnvExample(rel) {
			base = analysis.EnvExamples[0]
		}
		for _, sig := range e.signals {
			if (sig.Config || !config) && slices.Contains(sig.File, base) && sig.shows(s.code(rel)) {
				return rel, true
			}
		}
	}
	return "", false
}

func (sig dbSignal) shows(content string) bool {
	for _, text := range sig.Contains {
		if strings.Contains(content, text) {
			return true
		}
	}
	return sig.re != nil && sig.re.MatchString(content)
}

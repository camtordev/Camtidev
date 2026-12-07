package stack

import (
	"path"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

// databaseEngines applies the database signals to every file; the evidence of an engine is the first file, in
// path order, that shows it.
func (d *Detector) databaseEngines(s *scan) []analysis.Database {
	var out []analysis.Database
	for _, engine := range d.rules.databases {
		if file := engine.evidence(s); file != "" {
			out = append(out, analysis.Database{Engine: engine.engine, Evidence: file})
		}
	}
	slices.SortFunc(out, func(a, b analysis.Database) int { return strings.Compare(a.Engine, b.Engine) })
	return out
}

func (e dbEngine) evidence(s *scan) string {
	for _, rel := range s.files {
		base := path.Base(rel)
		for _, sig := range e.signals {
			if slices.Contains(sig.File, base) && sig.shows(string(s.read(rel))) {
				return rel
			}
		}
	}
	return ""
}

func (sig dbSignal) shows(content string) bool {
	for _, text := range sig.Contains {
		if strings.Contains(content, text) {
			return true
		}
	}
	return sig.re != nil && sig.re.MatchString(content)
}

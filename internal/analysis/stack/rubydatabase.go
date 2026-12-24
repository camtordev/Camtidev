package stack

import (
	"path"
	"regexp"
	"slices"

	"github.com/camtordev/bunji/internal/analysis"
)

var (
	yamlSection = regexp.MustCompile(`(?m)^(\w+):[ \t]*(?:&(\w+))?`)
	yamlAdapter = regexp.MustCompile(`(?m)^[ \t]+adapter:[ \t]*["']?(\w+)`)
	yamlMerge   = regexp.MustCompile(`(?m)^[ \t]+<<:[ \t]*\*(\w+)`)
)

// railsEngines are the engines of the adapters of Rails.
var railsEngines = map[string]string{"postgresql": "postgresql", "postgis": "postgresql", "mysql2": "mysql",
	"trilogy": "mysql", "sqlite3": "sqlite"}

// railsDatabase returns the database that config/database.yml gives to development, the environment in which Rails runs
// unless something says otherwise. Many projects have there another one for production, whose driver is in the Gemfile
// too, so the Gemfile says nothing.
func (s *scan) railsDatabase() (analysis.Database, bool) {
	for _, rel := range s.files {
		if path.Base(rel) != "database.yml" || path.Base(path.Dir(rel)) != "config" {
			continue
		}
		if engine := railsEngines[developmentAdapter(s.code(rel))]; engine != "" {
			return analysis.Database{Engine: engine, Evidence: rel}, true
		}
	}
	return analysis.Database{}, false
}

// developmentAdapter reads the sections of a database.yml by hand: its ERB makes many of them invalid YAML.
func developmentAdapter(text string) string {
	sections, anchors := map[string]string{}, map[string]string{}
	starts := yamlSection.FindAllStringSubmatchIndex(text, -1)
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		sections[text[at[2]:at[3]]] = text[at[1]:end]
		if at[4] >= 0 {
			anchors[text[at[4]:at[5]]] = text[at[1]:end]
		}
	}
	section := sections["development"]
	if m := yamlAdapter.FindStringSubmatch(section); m != nil {
		return m[1]
	}
	if merged := yamlMerge.FindStringSubmatch(section); merged != nil {
		if m := yamlAdapter.FindStringSubmatch(anchors[merged[1]]); m != nil {
			return m[1]
		}
	}
	return ""
}

// withRailsDatabase leaves the database of Rails as the only SQL one.
func (s *scan) withRailsDatabase(found []analysis.Database) []analysis.Database {
	db, ok := s.railsDatabase()
	if !ok {
		return found
	}
	return append(slices.DeleteFunc(found, func(f analysis.Database) bool { return f.Engine != mongoDB }), db)
}

func isRuby(c analysis.Component) bool { return c.Language == "ruby" }

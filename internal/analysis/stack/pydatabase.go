package stack

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

var (
	// pythonText matches the texts between triple quotes, which are documentation or code that the dev turned off.
	pythonText = regexp.MustCompile(`(?s)""".*?"""|'''.*?'''`)
	// pythonComment matches a line that only has a comment.
	pythonComment = regexp.MustCompile(`(?m)^[ \t]*#.*$`)
	// djangoSQLite matches the engine that "startproject" writes in the settings of Django, and usesSQLite also the
	// address of a file.
	djangoSQLite = regexp.MustCompile(`["']django\.db\.backends\.sqlite3["']`)
	usesSQLite   = regexp.MustCompile(`["']django\.db\.backends\.sqlite3["']|["']sqlite:///`)
	pythonTest   = regexp.MustCompile(`(^|/)(tests?|migrations|docs)/|(^|/)(test_[^/]*|[^/]*_test|tests|conftest)\.py$`)
)

func isPython(c analysis.Component) bool { return c.Language == "python" }

// withPythonDatabases completes the SQL engines found with the ones that the Python code shows: the address of a
// database chooses between several drivers, and it gives the engine that nothing else named. So does the import of a
// driver when the code does not use SQLite.
func (d *Detector) withPythonDatabases(s *scan, found []analysis.Database) []analysis.Database {
	isSQL := func(db analysis.Database) bool { return db.Engine != mongoDB }
	named := slices.ContainsFunc(found, isSQL)
	code := d.pythonDatabases(s, true)
	if len(code) == 0 && !named && !s.pythonShows(usesSQLite) {
		code = d.pythonDatabases(s, false)
	}
	if !named {
		return append(found, code...)
	}
	chosen := func(db analysis.Database) bool {
		return slices.ContainsFunc(code, func(c analysis.Database) bool { return c.Engine == db.Engine })
	}
	if !slices.ContainsFunc(found, chosen) {
		return found
	}
	return slices.DeleteFunc(found, func(db analysis.Database) bool { return isSQL(db) && !chosen(db) })
}

// pythonDatabases returns the engines that the Python code shows, with their first file: with config, by an address or
// the settings of Django, and without it by the import of a driver.
func (d *Detector) pythonDatabases(s *scan, config bool) []analysis.Database {
	var out []analysis.Database
	for _, engine := range d.rules.databases {
		for _, sig := range engine.signals {
			if !sig.Code || sig.Config != config || slices.ContainsFunc(out, func(db analysis.Database) bool {
				return db.Engine == engine.engine
			}) {
				continue
			}
			if i := slices.IndexFunc(s.files, func(rel string) bool {
				return isPythonCode(rel) && sig.shows(s.pythonCode(rel))
			}); i >= 0 {
				out = append(out, analysis.Database{Engine: engine.engine, Evidence: s.files[i]})
			}
		}
	}
	return out
}

// pythonShows reports whether the Python code of the project, without its tests, matches re.
func (s *scan) pythonShows(re *regexp.Regexp) bool {
	return slices.ContainsFunc(s.files, func(rel string) bool {
		return isPythonCode(rel) && re.MatchString(pythonBody(s.read(rel)))
	})
}

func isPythonCode(rel string) bool { return path.Ext(rel) == ".py" && !pythonTest.MatchString(rel) }

func pythonBody(text []byte) string {
	return pythonComment.ReplaceAllString(pythonText.ReplaceAllString(string(text), ""), "")
}

// pythonCode returns the code of a Python file without comments. When some settings of Django have SQLite, which is
// what the project uses unless told otherwise, the other ones are of another place and show nothing, except the ones
// that manage.py loads.
func (s *scan) pythonCode(rel string) string {
	code := pythonBody(s.read(rel))
	if !strings.Contains(code, "DATABASES") {
		return code
	}
	if djangoSQLite.MatchString(code) || !s.loadedByManage(rel) && s.pythonShows(djangoSQLite) {
		return ""
	}
	return code
}

// settingsModule matches the settings that manage.py loads when nothing says others.
var settingsModule = regexp.MustCompile(`DJANGO_SETTINGS_MODULE["']\s*,\s*["']([\w.]+)["']`)

func (s *scan) loadedByManage(rel string) bool {
	return slices.ContainsFunc(s.files, func(manage string) bool {
		if path.Base(manage) != "manage.py" {
			return false
		}
		m := settingsModule.FindSubmatch(s.read(manage))
		return m != nil && path.Join(folder(manage), strings.ReplaceAll(string(m[1]), ".", "/")+".py") == rel
	})
}

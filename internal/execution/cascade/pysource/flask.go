package pysource

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	// flaskApp matches the variable of a module that holds the application when the module is loaded.
	flaskApp = regexp.MustCompile(
		`(?m)^(\w+)\s*(?::[^=\n]+)?=\s*(?:\w+\.)*(?:Flask|create_app|make_app|create_application)\(`)
	// importedApp matches the import of an application that another module makes, as run.py does.
	importedApp = regexp.MustCompile(`(?m)^from\s+[\w.]+\s+import\s+(?:[^\n#]*[\s,(])?(app|application)\b`)
	// flaskFactory matches the functions that Flask calls by itself when they need nothing.
	flaskFactory = regexp.MustCompile(`(?m)^def\s+(?:create_app|make_app)\(([^)]*)\)`)
	// flaskCommand matches a command of the application and its function, up to the next definition.
	flaskCommand = regexp.MustCompile(
		`(?m)^[ \t]*@\w+\.cli\.command\(([^\n]*)\)[ \t]*\n(?:[ \t]*@[^\n]*\n)*[ \t]*def\s+(\w+)\(`)
	nextTopLevel = regexp.MustCompile(`(?m)^[ \t]*(?:@|def\s)`)
	quotedName   = regexp.MustCompile(`^\s*(?:name\s*=\s*)?['"]([\w-]+)['"]`)
	dropsIfAsked = regexp.MustCompile(`(?m)^\s*if\s+\w*drop`)
)

// entryModules are the usual names of the module that holds the application, the most likely first.
var entryModules = []string{"wsgi", "app", "main", "manage", "run", "application", "server"}

// FlaskApp returns the value of FLASK_APP that loads the application: a module of the root, or a package with its
// application or with a factory that needs nothing. It returns "" when none is sure.
func (s *Source) FlaskApp() string {
	root := s.in(".")
	slices.SortStableFunc(root, func(a, b file) int { return entryRank(a) - entryRank(b) })
	for _, find := range []func(code string) (string, bool){madeApp, reexportedApp, factory} {
		for _, f := range root {
			if variable, ok := find(f.code); ok {
				return strings.TrimSuffix(f.path, ".py") + variable
			}
		}
	}
	for _, name := range append([]string{"__init__"}, entryModules...) {
		for _, dir := range s.folders {
			if strings.Contains(dir, "/") {
				continue
			}
			code := s.code(path.Join(dir, name+".py"))
			variable, ok := madeApp(code)
			if !ok {
				variable, ok = factory(code)
			}
			if ok {
				return strings.TrimSuffix(dir+"."+name, ".__init__") + variable
			}
		}
	}
	return ""
}

func entryRank(f file) int {
	if i := slices.Index(entryModules, strings.TrimSuffix(f.path, ".py")); i >= 0 {
		return i
	}
	return len(entryModules)
}

// madeApp finds the application that the module makes. Flask finds "app" and "application" by itself; any other name
// goes after a colon.
func madeApp(code string) (string, bool) {
	found := flaskApp.FindAllStringSubmatch(code, -1)
	for _, m := range found {
		if m[1] == "app" || m[1] == "application" {
			return "", true
		}
	}
	if len(found) > 0 {
		return ":" + found[0][1], true
	}
	return "", false
}

func reexportedApp(code string) (string, bool) { return "", importedApp.MatchString(code) }

// factory finds a factory whose arguments all have a value.
func factory(code string) (string, bool) {
	m := flaskFactory.FindStringSubmatch(code)
	if m == nil {
		return "", false
	}
	for arg := range strings.SplitSeq(m[1], ",") {
		if arg = strings.TrimSpace(arg); arg != "" && !strings.Contains(arg, "=") && !strings.HasPrefix(arg, "*") {
			return "", false
		}
	}
	return "", true
}

// DefinesApp reports whether the module at the root called name has an application called "app", as Railpack expects.
func (s *Source) DefinesApp(name string) bool { return ownApp.MatchString(s.code(name)) }

var ownApp = regexp.MustCompile(`(?m)^app\s*(?::[^=\n]+)?=|^from\s+[\w.]+\s+import\s+(?:[^\n#]*[\s,(])?app\b`)

// Listens reports whether running the module at the root called name opens a server that other containers reach: it
// says its address, and without one Flask only answers to its own machine.
func (s *Source) Listens(name string) bool { return saysHost.MatchString(s.code(name)) }

var saysHost = regexp.MustCompile(`0\.0\.0\.0|\bhost\s*=`)

// CreateTablesCommand returns the command of the Flask application that creates its tables, or "". One that deletes
// what there is without being asked to is never returned.
func (s *Source) CreateTablesCommand() string {
	for _, f := range s.files {
		for _, m := range flaskCommand.FindAllStringSubmatchIndex(f.code, -1) {
			body := f.code[m[1]:]
			if end := nextTopLevel.FindStringIndex(body); end != nil {
				body = body[:end[0]]
			}
			drops := strings.Contains(body, "drop_all") && !dropsIfAsked.MatchString(body)
			if !strings.Contains(body, "create_all(") || drops {
				continue
			}
			if q := quotedName.FindStringSubmatch(f.code[m[2]:m[3]]); q != nil {
				return q[1]
			}
			return strings.ReplaceAll(f.code[m[4]:m[5]], "_", "-")
		}
	}
	return ""
}

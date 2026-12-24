package pysource

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Packages are the packages that a project needs and no manifest names.
type Packages struct {
	// Known are the ones whose name on PyPI is sure, as "Pillow" or "Django==2.1.*".
	Known []string
	// Guessed are the modules that nothing else explains, taken for packages of the same name. One may not exist.
	Guessed []string
}

var (
	// importLine matches "import a.b as c, d"; prose that starts with that word hardly ever has this form.
	importLine = regexp.MustCompile(`^\s*import\s+([A-Za-z_][\w.]*(?:\s+as\s+\w+)?` +
		`(?:\s*,\s*[A-Za-z_][\w.]*(?:\s+as\s+\w+)?)*)\s*(?:[#;].*)?$`)
	// fromLine matches "from a.b import c", never a relative one.
	fromLine = regexp.MustCompile(`^\s*from\s+([A-Za-z_][\w.]*)\s+import\b`)
	// settingsList matches the lists of a Django settings module that name modules to load.
	settingsList = regexp.MustCompile(`(?m)^\s*(?:\w*_APPS|MIDDLEWARE|MIDDLEWARE_CLASSES|AUTHENTICATION_BACKENDS)\s*` +
		`\+?=\s*[\[(]([^\])]*)`)
	quotedModule = regexp.MustCompile(`['"]([A-Za-z_]\w*)[\w.]*['"]`)
	packageName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// implied are the packages that the code needs without importing them.
var implied = []struct {
	when *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`\bImageField\(`), "Pillow"},
	{regexp.MustCompile(`django\.db\.backends\.postgresql|\bpostgres(?:ql)?(?:\+psycopg2)?://`), "psycopg2-binary"},
	{regexp.MustCompile(`mysql\+pymysql://`), "PyMySQL"},
	{regexp.MustCompile(`django\.db\.backends\.mysql|\bmysql(?:\+mysqldb)?://`), "mysqlclient"},
	{regexp.MustCompile(`\bwtforms\.validators\b[^\n]*\bEmail\b`), "email-validator"},
}

// Packages returns what the code of the project imports or names in its Django settings and is neither of Python nor
// of the project.
func (s *Source) Packages() Packages {
	known, guessed := map[string]bool{}, map[string]bool{}
	add := func(module string, optional bool) {
		if stdlib[module] || s.atRoot(module) {
			return
		}
		switch name, ok := PackageOf(module); {
		case ok:
			known[name] = true
		case !optional && !s.names[module] && packageName.MatchString(module):
			guessed[strings.ReplaceAll(module, "_", "-")] = true
		}
	}
	for _, f := range s.files {
		eachImport(f.code, add)
		if strings.Contains(f.path, "settings") {
			eachSetting(f.code, add)
		}
	}
	for _, x := range implied {
		if s.mentions(x.when) && (x.name != "mysqlclient" || !known["PyMySQL"]) {
			known[x.name] = true
		}
	}
	return Packages{Known: slices.Sorted(maps.Keys(known)), Guessed: slices.Sorted(maps.Keys(guessed))}
}

// PackageOf returns the package of PyPI that gives a module, when it is a known one.
func PackageOf(module string) (string, bool) {
	if name, ok := pypi[module]; ok {
		return name, true
	}
	return strings.ReplaceAll(module, "_", "-"), sameName[module]
}

// atRoot reports whether module is of the project: it is in its root or next to manage.py, where Python looks first.
func (s *Source) atRoot(module string) bool {
	for _, dir := range []string{".", s.ManageDir()} {
		p := path.Join(dir, module)
		isFile := func(f file) bool { return f.path == p+".py" }
		if slices.Contains(s.folders, p) || slices.ContainsFunc(s.files, isFile) {
			return true
		}
	}
	return false
}

// eachSetting calls add with the first name of every module that the lists of a settings module load.
func eachSetting(code string, add func(module string, optional bool)) {
	for _, list := range settingsList.FindAllStringSubmatch(code, -1) {
		for _, m := range quotedModule.FindAllStringSubmatch(list[1], -1) {
			add(m[1], false)
		}
	}
}

// eachImport calls add with the first name of every import of code. The one right after "try:" is optional: the project
// goes on without it.
func eachImport(code string, add func(module string, optional bool)) {
	previous := ""
	for line := range strings.Lines(code) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		optional := previous == "try:"
		previous = trimmed
		if m := fromLine.FindStringSubmatch(line); m != nil {
			add(firstName(m[1]), optional)
			continue
		}
		if m := importLine.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
			for part := range strings.SplitSeq(m[1], ",") {
				add(firstName(strings.Fields(part)[0]), optional)
			}
		}
	}
}

func firstName(module string) string {
	name, _, _ := strings.Cut(module, ".")
	return name
}

package sandbox

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxConfigFile bounds the source files read for required variables; a settings file is far smaller.
const maxConfigFile = 1 << 20

const databaseURLName = "DATABASE_URL"

// Reads of a variable that stop the application when it is not set.
var (
	// pyEnviron matches os.environ['X']; an assignment to it is left out by the caller.
	pyEnviron = regexp.MustCompile(`os\.environ\[\s*['"]([A-Z][A-Z0-9_]*)['"]\s*\]\s*(=[^=])?`)
	// pyDecouple matches config('X') of python-decouple, with its other arguments.
	pyDecouple = regexp.MustCompile(`\bconfig\(\s*['"]([A-Z][A-Z0-9_]*)['"]([^\n]*)`)
	// decoupleImport matches the import that makes config that of python-decouple.
	decoupleImport = regexp.MustCompile(`^\s*(from|import)\s+decouple\b`)
	// rubyFetch matches ENV.fetch("X"); a default follows as a second argument or as a block.
	rubyFetch = regexp.MustCompile(`\bENV\.fetch\(\s*['"]([A-Z][A-Z0-9_]*)['"]\s*\)\s*(\{|do\b)?`)
	// javaDotenv matches dotenv.get("X"), of the dotenv of Java and Kotlin, which has a second argument for a default.
	javaDotenv = regexp.MustCompile(`\b[dD]ot[eE]nv\.get\(\s*"([A-Z][A-Z0-9_]*)"\s*\)()`)
	// databasePart matches a part of the address of the database that a settings module takes from a variable, whatever
	// name it has: "NAME": os.environ.get("NAME").
	databasePart = regexp.MustCompile(`^\s*['"](NAME|USER|PASSWORD|HOST|PORT)['"]\s*:\s*(?:str\(|int\()?\s*` +
		`(?:os\.environ\.get\(|os\.environ\[|os\.getenv\(|getenv\(|config\(|env(?:\.\w+)?\()\s*['"](\w+)['"]`)
	// converted matches a number read from a variable without a default: int(os.getenv("MAIL_PORT")) stops without it.
	converted = regexp.MustCompile(`\b(?:int|float)\(\s*(?:os\.)?(?:getenv|environ\.get)\(\s*` +
		`['"]([A-Z][A-Z0-9_]*)['"]\s*\)\s*\)`)
	// pyRead matches a read of a variable in Python with nothing in its place: os.getenv("POSTGRES_HOST").
	pyRead = regexp.MustCompile(`\b(?:getenv|environ\.get)\(\s*['"]([A-Z][A-Z0-9_]*)['"]\s*\)`)
	// railsPart matches a part of the address of the database that config/database.yml takes from a variable:
	// url: <%= ENV["DEV_DATABASE_URL"] %>.
	railsPart = regexp.MustCompile(`^\s*(url|database|username|password|host|port):\s*<%=\s*ENV(?:\[|\.fetch\(?)\s*` +
		`['"]([A-Z][A-Z0-9_]*)['"]`)
	// jsNeeded matches process.env.GOOGLE_CLIENT_ID, process.env.SESSION_SECRET and the like. Without the credential of
	// a login provider or the secret of the sessions the application stops, or fails in every page (passport and
	// express-session throw); any other variable is only undefined, so it is not asked for.
	jsNeeded = regexp.MustCompile(`\bprocess\.env\.([A-Z][A-Z0-9_]*_CLIENT_ID|` +
		`(?:[A-Z0-9]+_)*SECRET(?:_KEY)?)\b\s*(\|\||\?\?|=[^=])?`)
	// providerVar matches the credentials of a login provider, which the sandbox simulates.
	providerVar = regexp.MustCompile(`_CLIENT_(?:ID|SECRET)$`)
	// jsSwitch matches a read that asks whether a secret is there, to turn a service on: an invented value would send
	// the application to it. "if (!process.env.X)" is not one, since it usually stops the application.
	jsSwitch = regexp.MustCompile(`(?:\bif\s*\(\s*|&&\s*)(?:!!\s*)?process\.env\.([A-Z][A-Z0-9_]*)\s*(?:\)|&&)|` +
		`(?:^|[^!\w.\s]|\breturn)\s*process\.env\.([A-Z][A-Z0-9_]*)\s*(?:&&|\?[^?.])`)
	// urlRead matches a read of DATABASE_URL, by its name or through django-environ and dj-database-url. The last group
	// is its default, which stays: the hooks of the sandbox send that address where it belongs.
	urlRead = regexp.MustCompile(`(?:(?:getenv|environ\.get|\benv)\(\s*['"]DATABASE_URL['"]\s*\)|` +
		`\bprocess\.env\.DATABASE_URL\b|\benv\.db\(\s*\)|\bdj_database_url\.config\()` +
		`(\s*or\b|\s*\|\||\s*\?\?|\s*=[^=]|[^)]*\bdefault\s*=)?`)
	// prismaEnv matches env("X") in a Prisma schema, which takes no default.
	prismaEnv = regexp.MustCompile(`\benv\(\s*"([A-Z][A-Z0-9_]*)"\s*\)()`)
	// prismaURL matches the addresses of the database in it: a schema may have one for the application and another,
	// with any name, for the migrations (Gas-Agency-System).
	prismaURL = regexp.MustCompile(`\b(?:url|directUrl)\s*=\s*env\(\s*"([A-Z][A-Z0-9_]*)"`)
)

// RequiredVars returns the variables the code of a component reads without a default, sorted by name, so a project
// without .env.example gets them too. A boolean one is off; the others have no value: GenerateEnv gives one to the
// secrets and the connections of the sandbox, and reports the rest. Only names are read, never a .env file.
func RequiredVars(src, dir string) ([]Var, error) {
	found := required{addresses: map[string]bool{}, unset: map[string]string{},
		decouple: map[string]string{}, switches: map[string]bool{}, parts: map[string]string{},
		optional: map[string]bool{}}
	root := filepath.Join(src, dir)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			if p != root && skipsRequired(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		return found.read(p, d)
	})
	if err != nil {
		return nil, fmt.Errorf("sandbox: read required variables: %w", err)
	}
	vars := found.list()
	vars = append(vars, springVars(root)...)
	if usesNextAuth(root) {
		vars = append(vars, nextAuthVar(found.joined))
	}
	if _, err := os.Stat(filepath.Join(root, "artisan")); err == nil {
		// Every Laravel needs its key, and a project without .env.example names it nowhere: all its pages fail with 500
		// (online-voting-system).
		vars = append(vars, Var{Key: "APP_KEY"}, Var{Key: "LOG_CHANNEL", Value: "stderr"})
	}
	slices.SortFunc(vars, func(a, b Var) int { return strings.Compare(a.Key, b.Key) })
	return vars, nil
}

// required gathers the variables the files of a component read without a default. The reads of config('X') are kept
// apart: they count when some file imports python-decouple, since a settings module often takes config from its base
// module (from .base import *).
type required struct {
	unset, decouple map[string]string
	// parts are the variables with a part of the address of the database, and which one.
	parts map[string]string
	// optional are the variables of the database that the code reads and that may stay without a value.
	optional map[string]bool
	// addresses are the variables with the address of the database.
	addresses map[string]bool
	// switches are the secrets that turn a service of a JavaScript application on.
	switches     map[string]bool
	usesDecouple bool
	// readsURL is set when the code reads the address of its database from DATABASE_URL.
	readsURL bool
	// joined is set when the code writes a path right after the address of the application (nextauth.go).
	joined bool
}

// all returns the variables with their values.
func (r *required) all() map[string]string {
	maps.DeleteFunc(r.unset, func(name, _ string) bool { return r.switches[name] })
	if !r.usesDecouple {
		return r.unset
	}
	all := maps.Clone(r.unset)
	maps.Copy(all, r.decouple)
	return all
}

// list returns the variables with what is known of each one.
func (r *required) list() []Var {
	all := r.all()
	vars := make([]Var, 0, len(all))
	for k, v := range all {
		vars = append(vars, Var{Key: k, Value: v, Address: r.addresses[k] && k != databaseURLName})
	}
	for k := range r.optional {
		if _, ok := all[k]; !ok && r.parts[k] == "" {
			vars = append(vars, Var{Key: k, Optional: true})
		}
	}
	for k, part := range r.parts {
		vars = append(vars, Var{Key: k, Optional: true, Part: part})
	}
	if _, ok := all[databaseURLName]; r.readsURL && !ok {
		vars = append(vars, Var{Key: databaseURLName, Optional: true})
	}
	return vars
}

// read adds the variables of one file, when it is code of the application or a Prisma schema.
func (r *required) read(p string, d fs.DirEntry) error {
	ext := filepath.Ext(p)
	code := slices.Contains([]string{".py", ".rb", ".prisma", ".js", ".cjs", ".mjs", ".ts", ".tsx",
		".java", ".kt"}, ext)
	code = code || d.Name() == railsDatabaseFile
	if !d.Type().IsRegular() || !code || strings.HasPrefix(d.Name(), "test") {
		return nil
	}
	if info, err := d.Info(); err != nil || info.Size() > maxConfigFile {
		return err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	r.scan(ext, string(data))
	return nil
}

// skipsRequired reports whether a directory holds dependencies, tests or tool data instead of the application.
func skipsRequired(name string) bool {
	skipped := []string{"node_modules", "vendor", "venv", "env", "site-packages", "test", "tests", "spec"}
	return strings.HasPrefix(name, ".") || slices.Contains(skipped, name)
}

// scan adds the variables one source file reads without a default.
func (r *required) scan(ext, code string) {
	for line := range strings.Lines(code) {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		r.readsURL = r.readsURL || readsURL(line)
		switch ext {
		case ".rb":
			addUnset(r.unset, rubyFetch.FindAllStringSubmatch(line, -1))
			continue
		case ".yml":
			r.scanRailsDatabase(line)
			continue
		case ".prisma":
			addUnset(r.unset, prismaEnv.FindAllStringSubmatch(line, -1))
			if m := prismaURL.FindStringSubmatch(line); m != nil {
				r.addresses[m[1]] = true
			}
			continue
		case ".java", ".kt":
			addUnset(r.unset, javaDotenv.FindAllStringSubmatch(line, -1))
			continue
		case ".js", ".cjs", ".mjs", ".ts", ".tsx":
			r.scanScript(line)
			continue
		}
		r.scanPython(line)
	}
}

// railsDatabaseFile is the only file of its kind whose variables are read.
const railsDatabaseFile = "database.yml"

// railsParts are the parts of the address with the names of Rails.
var railsParts = map[string]string{"database": "NAME", "username": "USER", "password": "PASSWORD", "host": "HOST",
	"port": "PORT"}

// scanRailsDatabase notes the variables with the address of the database, or with a part of it.
func (r *required) scanRailsDatabase(line string) {
	m := railsPart.FindStringSubmatch(line)
	if m == nil {
		return
	}
	if m[1] == "url" {
		r.unset[m[2]], r.addresses[m[2]] = "", true
		return
	}
	r.parts[m[2]] = railsParts[m[1]]
}

// scanPython adds the variables that a line of Python reads without a default.
func (r *required) scanPython(line string) {
	if m := databasePart.FindStringSubmatch(line); m != nil {
		r.parts[m[2]] = m[1]
	}
	for _, m := range pyRead.FindAllStringSubmatch(line, -1) {
		// The address of the database is the one thing that the sandbox always knows.
		if databaseName.MatchString(m[1]) && !otherStore.MatchString(m[1]) {
			r.optional[m[1]] = true
		}
	}
	for _, m := range converted.FindAllStringSubmatch(line, -1) {
		r.unset[m[1]] = "1"
	}
	r.usesDecouple = r.usesDecouple || decoupleImport.MatchString(line)
	addUnset(r.unset, pyEnviron.FindAllStringSubmatch(line, -1))
	if m := pyDecouple.FindStringSubmatch(line); m != nil && !strings.Contains(m[2], "default") {
		r.decouple[m[1]] = ""
		if strings.Contains(m[2], "cast=bool") {
			r.decouple[m[1]] = "False"
		}
	}
}

// scanScript adds the variables that a line of JavaScript needs, and notes the ones that only turn a service on.
func (r *required) scanScript(line string) {
	r.joined = r.joined || joinedURL.MatchString(line)
	addUnset(r.unset, jsNeeded.FindAllStringSubmatch(line, -1))
	for _, m := range jsSwitch.FindAllStringSubmatch(line, -1) {
		if name := m[1] + m[2]; !providerVar.MatchString(name) {
			r.switches[name] = true
		}
	}
}

// readsURL reports whether a line reads DATABASE_URL without a default.
func readsURL(line string) bool {
	m := urlRead.FindStringSubmatch(line)
	return m != nil && m[1] == ""
}

// addUnset adds the matches whose second group is empty: neither an assignment nor a read with a default.
func addUnset(found map[string]string, matches [][]string) {
	for _, m := range matches {
		if _, ok := found[m[1]]; !ok && m[2] == "" {
			found[m[1]] = ""
		}
	}
}

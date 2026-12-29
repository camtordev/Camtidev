package sandbox

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ddlAuto is the property of Spring that creates the tables of the entities.
const ddlAuto = "SPRING_JPA_HIBERNATE_DDL_AUTO"

var (
	// springRead matches ${JWT_SECRET} and ${JWT_SECRET:} in the properties of Spring: a variable without a value.
	springRead = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*)(:)?\}`)
	// springAddress matches the address of the database when the project keeps all of it in a variable with a name of
	// its own: url=${DB_URL}?createDatabaseIfNotExist=true.
	springAddress = regexp.MustCompile(`^\s*(?:spring\.datasource\.(?:hikari\.)?)?(?:jdbc-)?url\s*[:=]\s*["']?` +
		`\$\{([A-Z][A-Z0-9_]*)\}(?:["'?;]|\s*$)`)
	// springDDL matches the property that makes Hibernate create the tables.
	springDDL = regexp.MustCompile(`(?m)^\s*(?:spring\.jpa\.hibernate\.)?ddl-auto\s*[:=].*\b(?:create|update)\b`)
	// springEntity matches the import of the entities that Hibernate keeps in tables.
	springEntity = regexp.MustCompile(`(?m)^import\s+(?:jakarta|javax)\.persistence\.`)
)

// spring gathers what the files of a Spring application say of its variables and its tables.
type spring struct {
	unset map[string]string
	// addresses are the ones with the whole address of the database.
	addresses map[string]bool
	// makesTables is set when Hibernate already creates them, scripts when a file of SQL or of a tool may do it.
	makesTables, scripts, entities bool
}

// read notes one file of the component; p is its path with slashes.
func (s *spring) read(p, text string) {
	name := path.Base(p)
	switch path.Ext(name) {
	case ".java":
		s.entities = s.entities || springEntity.MatchString(text)
	case ".properties", ".yml", ".yaml":
		if !strings.HasPrefix(name, "application") {
			return
		}
		s.makesTables = s.makesTables || springDDL.MatchString(text)
		for line := range strings.Lines(text) {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") {
				s.readLine(line)
			}
		}
	}
}

// readLine notes the variables of a line that have a value to get: the database of the sandbox and the secrets. Any
// other is asked for when Spring says that it does not start without it. An empty password is one, but an empty secret
// is not.
func (s *spring) readLine(line string) {
	if m := springAddress.FindStringSubmatch(line); m != nil && !otherStore.MatchString(m[1]) {
		s.unset[m[1]], s.addresses[m[1]] = "", true
	}
	for _, m := range springRead.FindAllStringSubmatch(line, -1) {
		secret, empty := secretName.MatchString(m[1]), m[2] != ""
		if empty && strings.Contains(m[1], "PASSWORD") {
			continue
		}
		if secret || !empty && databaseName.MatchString(m[1]) {
			s.unset[m[1]] = ""
		}
	}
}

// vars returns the variables that the application needs. When nothing in the project creates its tables, the author
// made them by hand in a database of theirs, and Hibernate makes them here from the same entities
// (AmmaPickles-Ecommerce).
func (s *spring) vars() []Var {
	var out []Var
	for name := range s.unset {
		out = append(out, Var{Key: name, Address: s.addresses[name]})
	}
	if s.entities && !s.makesTables && !s.scripts {
		out = append(out, Var{Key: ddlAuto, Value: "update"})
	}
	return out
}

// springVars reads the variables of a Spring application at root; one of another kind has none.
func springVars(root string) []Var {
	s := spring{unset: map[string]string{}, addresses: map[string]bool{}}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // what cannot be read says nothing
		}
		if d.IsDir() {
			if p != root && skipsRequired(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		s.visit(p, d)
		return nil
	})
	if !s.entities {
		s.unset = nil
	}
	return s.vars()
}

// visit notes a file of the project at p.
func (s *spring) visit(p string, d fs.DirEntry) {
	slashed := filepath.ToSlash(p)
	s.scripts = s.scripts || strings.HasSuffix(slashed, ".sql") || strings.Contains(slashed, "/db/changelog") ||
		strings.Contains(slashed, "/db/migration")
	if !slices.Contains([]string{".java", ".properties", ".yml", ".yaml"}, filepath.Ext(p)) {
		return
	}
	if info, err := d.Info(); err != nil || !info.Mode().IsRegular() || info.Size() > maxConfigFile {
		return
	}
	if data, err := os.ReadFile(p); err == nil {
		s.read(slashed, string(data))
	}
}

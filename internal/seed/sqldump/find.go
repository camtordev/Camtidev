package sqldump

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Engines of the files, with the names that the sandbox gives them.
const (
	EngineMySQL    = "mysql"
	EnginePostgres = "postgresql"
	// otherEngine stands for the engines that the sandbox does not run as a service.
	otherEngine = "other"
)

// Limits of the search: a larger file is not read, and neither are more files.
const (
	maxFile  = 64 << 20
	maxFiles = 200
)

// skippedDirs hold SQL that is not the database of the application: dependencies, build results, tests and the
// migrations that a tool applies in its own way.
var skippedDirs = []string{"node_modules", "vendor", "target", "build", "dist", "out", "bin", "obj", "venv", "test",
	"tests", "spec", "testdata", "fixtures", "migration", "migrations", "migrate", "changelog", "changelogs",
	"liquibase", "flyway", "alembic", "prisma", "drizzle", "versions", "upgrade", "upgrades", "updates", "patches"}

// undoWords name a file that undoes the database, and changeWords one that changes a database that already exists.
var (
	undoWords   = []string{"down", "rollback", "undo", "revert", "uninstall"}
	changeWords = []string{"upgrade", "update", "patch", "alter", "migration", "migrate"}
)

// numbered matches the name of a file that is a step of a sequence: 05-update-users-table.sql.
var numbered = regexp.MustCompile(`^\d+[-_. ]`)

// flywayName matches the names of the migrations of Flyway, wherever they are.
var flywayName = regexp.MustCompile(`^([VUB]\d[\w.]*|R)__`)

// engineWords are the words of a path that name the engine of a file.
var engineWords = map[string]string{"mysql": EngineMySQL, "mariadb": EngineMySQL, "postgres": EnginePostgres,
	"postgresql": EnginePostgres, "pgsql": EnginePostgres, "psql": EnginePostgres, "pg": EnginePostgres,
	"h": otherEngine, "hsqldb": otherEngine, "derby": otherEngine, "oracle": otherEngine, "mssql": otherEngine,
	"sqlserver": otherEngine, "sqlite": otherEngine}

// Find returns the files under src that create and fill the database of the project in engine, in the order to load
// them; none when the project has no such files.
func Find(src, engine string) []File {
	var files []File
	for _, path := range sqlFiles(src) {
		if !forEngine(path, engine) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(path)))
		if err != nil {
			continue
		}
		f := parse(path, strings.TrimPrefix(string(data), "\ufeff"), engine)
		if f.latin = !utf8.Valid(data); f.dialect == "" || f.dialect == engine {
			files = append(files, f)
		}
	}
	return choose(files, readme(src))
}

// sqlFiles lists the SQL files of src that may create its database, the least deep first.
func sqlFiles(src string) []string {
	var out []string
	_ = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable folder only means that no file was found in it
		}
		name := strings.ToLower(d.Name())
		if d.IsDir() {
			if path != src && (strings.HasPrefix(name, ".") || slices.Contains(skippedDirs, name)) {
				return filepath.SkipDir
			}
			return nil
		}
		// A link could lead out of the project.
		if !d.Type().IsRegular() || filepath.Ext(name) != ".sql" || !mayCreate(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxFile {
			return nil
		}
		if rel, err := filepath.Rel(src, path); err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b string) int { return strings.Count(a, "/") - strings.Count(b, "/") })
	return out[:min(len(out), maxFiles)]
}

// mayCreate reports whether the name of a file is not that of a migration or of a script that undoes one. A step of a
// sequence may change what the ones before it created.
func mayCreate(name string) bool {
	return !flywayName.MatchString(name) && !named(name, undoWords) &&
		(numbered.MatchString(name) || !named(name, changeWords))
}

// named reports whether the name of a file has one of the words.
func named(name string, list []string) bool {
	return slices.ContainsFunc(words(name), func(w string) bool { return slices.Contains(list, w) })
}

// forEngine reports whether the path of a file does not name another engine only.
func forEngine(path, engine string) bool {
	other := false
	for _, w := range words(path) {
		if e := engineWords[w]; e == engine {
			return true
		} else if e != "" {
			other = true
		}
	}
	return !other
}

var wordBreak = regexp.MustCompile(`([a-z])([A-Z])`)

// words returns the lowercase words of a path, without its numbers.
func words(path string) []string {
	path = wordBreak.ReplaceAllString(path, "$1 $2")
	return strings.FieldsFunc(strings.ToLower(path), func(r rune) bool { return r < 'a' || r > 'z' })
}

// readme returns the text of the README files at the root of src.
func readme(src string) string {
	entries, err := os.ReadDir(src)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasPrefix(strings.ToLower(e.Name()), "readme") {
			continue
		}
		if data, err := os.ReadFile(filepath.Join(src, e.Name())); err == nil {
			b.Write(data)
		}
	}
	return b.String()
}

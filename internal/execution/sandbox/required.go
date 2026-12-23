package sandbox

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxConfigFile bounds the source files read for required variables; a settings file is far smaller.
const maxConfigFile = 1 << 20

// Reads of a variable that stop the application when it is not set.
var (
	// pyEnviron matches os.environ['X']; an assignment to it is left out by the caller.
	pyEnviron = regexp.MustCompile(`os\.environ\[\s*['"]([A-Z][A-Z0-9_]*)['"]\s*\]\s*(=[^=])?`)
	// pyDecouple matches config('X') of python-decouple, with its other arguments.
	pyDecouple = regexp.MustCompile(`\bconfig\(\s*['"]([A-Z][A-Z0-9_]*)['"]([^\n]*)`)
	// rubyFetch matches ENV.fetch("X"); a default follows as a second argument or as a block.
	rubyFetch = regexp.MustCompile(`\bENV\.fetch\(\s*['"]([A-Z][A-Z0-9_]*)['"]\s*\)\s*(\{|do\b)?`)
)

// RequiredVars returns the variables the code of a component reads without a default, sorted by name, so a project
// without .env.example gets them too. A boolean one is off; the others have no value: GenerateEnv gives one to the
// secrets and the connections of the sandbox, and reports the rest. Only names are read, never a .env file.
func RequiredVars(src, dir string) ([]Var, error) {
	found := map[string]string{}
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
		return readRequired(p, d, found)
	})
	if err != nil {
		return nil, fmt.Errorf("sandbox: read required variables: %w", err)
	}
	vars := make([]Var, 0, len(found))
	for k, v := range found {
		vars = append(vars, Var{Key: k, Value: v})
	}
	slices.SortFunc(vars, func(a, b Var) int { return strings.Compare(a.Key, b.Key) })
	return vars, nil
}

// readRequired adds to found the variables of one file, when it is Python or Ruby code of the application.
func readRequired(p string, d fs.DirEntry, found map[string]string) error {
	ext := filepath.Ext(p)
	if !d.Type().IsRegular() || (ext != ".py" && ext != ".rb") || strings.HasPrefix(d.Name(), "test") {
		return nil
	}
	if info, err := d.Info(); err != nil || info.Size() > maxConfigFile {
		return err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	requiredIn(ext, string(data), found)
	return nil
}

// skipsRequired reports whether a directory holds dependencies, tests or tool data instead of the application.
func skipsRequired(name string) bool {
	skipped := []string{"node_modules", "vendor", "venv", "env", "site-packages", "test", "tests", "spec"}
	return strings.HasPrefix(name, ".") || slices.Contains(skipped, name)
}

// requiredIn adds to found the variables one source file reads without a default.
func requiredIn(ext, code string, found map[string]string) {
	decouple := strings.Contains(code, "decouple")
	for line := range strings.Lines(code) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if ext == ".rb" {
			addUnset(found, rubyFetch.FindAllStringSubmatch(line, -1))
			continue
		}
		addUnset(found, pyEnviron.FindAllStringSubmatch(line, -1))
		if m := pyDecouple.FindStringSubmatch(line); decouple && m != nil && !strings.Contains(m[2], "default") {
			found[m[1]] = ""
			if strings.Contains(m[2], "cast=bool") {
				found[m[1]] = "False"
			}
		}
	}
}

// addUnset adds the matches whose second group is empty: neither an assignment nor a read with a default.
func addUnset(found map[string]string, matches [][]string) {
	for _, m := range matches {
		if _, ok := found[m[1]]; !ok && m[2] == "" {
			found[m[1]] = ""
		}
	}
}

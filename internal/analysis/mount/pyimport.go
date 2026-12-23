package mount

import (
	"path"
	"regexp"
	"strings"
)

var (
	pyFromImport = regexp.MustCompile(`(?m)^[ \t]*from[ \t]+([.\w]+)[ \t]+import[ \t]+(\([^)]*\)|[^\n]+)`)
	pyImport     = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([\w.]+)(?:[ \t]+as[ \t]+(\w+))?[ \t]*$`)
	pyName       = regexp.MustCompile(`^(\w+)(?:\s+as\s+(\w+))?$`)
)

// pyImportRef is what a local name of a Python file refers to: name of module, or module itself when name is
// empty.
type pyImportRef struct {
	module string
	name   string
}

// pyImports returns the local names that the imports of a Python file bind.
func pyImports(text string) map[string]pyImportRef {
	out := map[string]pyImportRef{}
	for _, m := range pyFromImport.FindAllStringSubmatch(text, -1) {
		names := strings.Trim(strings.TrimSpace(m[2]), "()")
		for _, n := range strings.Split(names, ",") {
			nm := pyName.FindStringSubmatch(strings.TrimSpace(n))
			if nm == nil {
				continue
			}
			local := nm[1]
			if nm[2] != "" {
				local = nm[2]
			}
			out[local] = pyImportRef{module: m[1], name: nm[1]}
		}
	}
	for _, m := range pyImport.FindAllStringSubmatch(text, -1) {
		if m[2] != "" {
			out[m[2]] = pyImportRef{module: m[1]}
		} else if !strings.Contains(m[1], ".") {
			out[m[1]] = pyImportRef{module: m[1]}
		}
	}
	return out
}

// pyModule returns the file of the module mod imported from the file from: a relative module (".auth", "..")
// is looked up from the package of from; an absolute one ("app.auth") is the file whose path ends with it,
// nearest to from.
func (s *source) pyModule(from, mod string) string {
	var base string
	if strings.HasPrefix(mod, ".") {
		rest := strings.TrimLeft(mod, ".")
		dir := path.Dir(from)
		for range len(mod) - len(rest) - 1 {
			dir = path.Dir(dir)
		}
		base = path.Join(dir, strings.ReplaceAll(rest, ".", "/"))
		candidates := []string{path.Join(base, "__init__.py")}
		if rest != "" {
			candidates = append([]string{base + ".py"}, candidates...)
		}
		for _, c := range candidates {
			if s.has(c) {
				return c
			}
		}
		return ""
	}
	suffix := strings.ReplaceAll(mod, ".", "/")
	var found []string
	for _, rel := range s.paths {
		for _, c := range []string{suffix + ".py", suffix + "/__init__.py"} {
			if rel == c || strings.HasSuffix(rel, "/"+c) {
				found = append(found, rel)
			}
		}
	}
	return closest(from, found)
}

// subModule is the module name of name inside the package mod.
func subModule(mod, name string) string {
	if strings.HasSuffix(mod, ".") {
		return mod + name
	}
	return mod + "." + name
}

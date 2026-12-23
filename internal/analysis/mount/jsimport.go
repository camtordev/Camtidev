package mount

import (
	"path"
	"regexp"
	"strings"
)

var (
	jsRequire      = regexp.MustCompile(`\b(?:const|let|var|import)\s+(\w+)\s*=\s*require\(\s*['"]([^'"]+)['"]\s*\)`)
	jsRequireNamed = regexp.MustCompile(`\b(?:const|let|var)\s*\{([^}]*)\}\s*=\s*require\(\s*['"]([^'"]+)['"]\s*\)`)
	jsImport       = regexp.MustCompile(`\bimport\s+(?:(\w+)\s*,?\s*)?(?:\{([^}]*)\}|\*\s*as\s+(\w+))?\s*` +
		`from\s*['"]([^'"]+)['"]`)
	jsRequireCall = regexp.MustCompile(`^require\(\s*['"]([^'"]+)['"]\s*\)(?:\.\w+)*$`)
	jsExts        = []string{".js", ".ts", ".mjs", ".cjs"}
)

// jsImports returns the local names of a JavaScript or TypeScript file bound to another file of the project by a
// relative require() or import, with the file they come from.
func (s *source) jsImports(f *srcFile) map[string]string {
	out := map[string]string{}
	bind := func(local, spec string) {
		if target := s.jsModule(f.rel, spec); target != "" && local != "" {
			out[local] = target
		}
	}
	for _, m := range jsRequire.FindAllStringSubmatch(f.text, -1) {
		bind(m[1], m[2])
	}
	for _, m := range jsRequireNamed.FindAllStringSubmatch(f.text, -1) {
		for _, local := range jsNames(m[1], ":") {
			bind(local, m[2])
		}
	}
	for _, m := range jsImport.FindAllStringSubmatch(f.text, -1) {
		bind(m[1], m[4])
		bind(m[3], m[4])
		for _, local := range jsNames(m[2], " as ") {
			bind(local, m[4])
		}
	}
	return out
}

// jsNames returns the local names of a list such as "a, b as c" (sep " as ") or "a, b: c" (sep ":").
func jsNames(list, sep string) []string {
	var out []string
	for _, n := range strings.Split(list, ",") {
		n = strings.TrimSpace(n)
		if _, local, ok := strings.Cut(n, sep); ok {
			n = strings.TrimSpace(local)
		}
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

// jsModule returns the file a relative specifier ("./routes/users") means from the file from, trying the
// extensions and index files of Node; a bare package name is not a file of the project and returns "".
func (s *source) jsModule(from, spec string) string {
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") && spec != "." && spec != ".." {
		return ""
	}
	base := path.Join(path.Dir(from), spec)
	candidates := []string{base}
	if ext := path.Ext(base); ext == ".js" {
		candidates = append(candidates, strings.TrimSuffix(base, ext)+".ts")
	}
	for _, ext := range jsExts {
		candidates = append(candidates, base+ext)
	}
	for _, ext := range jsExts {
		candidates = append(candidates, path.Join(base, "index"+ext))
	}
	for _, c := range candidates {
		if s.has(c) {
			return c
		}
	}
	return ""
}

package mount

import (
	"regexp"
	"strings"
)

var (
	djangoRoute = regexp.MustCompile(`\b(path|re_path|url)\(`)
	// regexMeta are the characters that make a re_path prefix a pattern rather than a literal path.
	regexMeta = "()[]{}?*+|\\.<>"
)

// scanDjango mounts the URLconf of every include() under the route of the path(), re_path() or url() that
// includes it, nested includes under the prefix of the file that includes them.
func scanDjango(src *source, t *Table) {
	for _, f := range src.byLang(langPython) {
		if !strings.Contains(f.text, "include(") {
			continue
		}
		for _, m := range djangoRoute.FindAllStringSubmatchIndex(f.text, -1) {
			args, _, ok := callArgs(f.text, m[1]-1)
			parts := splitArgs(args)
			if !ok || len(parts) < 2 {
				continue
			}
			prefix, ok := djangoPrefix(f.text[m[2]:m[3]], parts[0])
			if !ok {
				continue
			}
			mod, ok := includedModule(parts[1])
			if !ok {
				continue
			}
			if target := src.pyModule(f.rel, mod); target != "" {
				t.file(target)
				t.g.mount(fileNode(target), fileNode(f.rel), prefix)
			}
		}
	}
}

// djangoPrefix returns the literal path of the route of an include: the route of path(), or the pattern of
// re_path() and url() without its anchors when it has no other regular expression syntax.
func djangoPrefix(fn, arg string) (string, bool) {
	v, ok := stringValue(arg)
	if !ok || fn == "path" {
		return v, ok
	}
	v = strings.TrimSuffix(strings.TrimPrefix(v, "^"), "$")
	if strings.ContainsAny(v, regexMeta) {
		return "", false
	}
	return v, true
}

// includedModule returns the dotted module of include('app.urls'), include(('app.urls', 'app')) or
// include('app.urls', namespace='app').
func includedModule(arg string) (string, bool) {
	rest, ok := strings.CutPrefix(arg, "include(")
	if !ok {
		return "", false
	}
	args, _, ok := callArgs("("+rest, 0)
	if !ok {
		return "", false
	}
	parts := splitArgs(args)
	if len(parts) == 0 {
		return "", false
	}
	first := parts[0]
	if strings.HasPrefix(first, "(") || strings.HasPrefix(first, "[") {
		inner := splitArgs(first[1 : len(first)-1])
		if len(inner) == 0 {
			return "", false
		}
		first = inner[0]
	}
	return stringValue(first)
}

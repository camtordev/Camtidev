package mount

import (
	"regexp"
	"strings"
)

var (
	springMapping = regexp.MustCompile(`@RequestMapping\s*\(`)
	// springClass matches, right after an annotation, the class that it decorates, past its other annotations.
	springClass = regexp.MustCompile(`^\s*(?:@[\w.]+\s*(?:\((?:[^()]|\([^()]*\))*\))?\s*)*` +
		`(?:(?:public|abstract|final)\s+)*(?:class|interface)\s+(\w+)`)
	javaType     = regexp.MustCompile(`\b(?:class|interface|enum)\s+(\w+)`)
	javaConstant = regexp.MustCompile(`\bString\s+([A-Z]\w*)\s*=\s*([^;]+);`)
)

// spring resolves the paths of the annotations, which can be constants of other classes.
type spring struct {
	// constants are the expressions of the String constants, by "Class.NAME".
	constants map[string]string
}

// scanSpring mounts the methods of each controller under the @RequestMapping of its class.
func scanSpring(src *source, t *Table) {
	files := src.byLang(langJava)
	sp := &spring{constants: map[string]string{}}
	for _, f := range files {
		m := javaType.FindStringSubmatch(f.text)
		if m == nil {
			continue
		}
		for _, c := range javaConstant.FindAllStringSubmatch(f.text, -1) {
			sp.constants[m[1]+"."+c[1]] = c[2]
		}
	}
	for _, f := range files {
		for _, m := range springMapping.FindAllStringIndex(f.text, -1) {
			args, end, ok := callArgs(f.text, m[1]-1)
			class := springClass.FindStringSubmatch(f.text[end:])
			if !ok || class == nil {
				continue // the annotation of a method: its whole path is in the fact of its route
			}
			n := varNode(f.rel, class[1])
			for _, p := range sp.paths(args, class[1]) {
				t.g.mount(n, "", p)
			}
			t.addLine(f.rel, f.line(m[0]), n)
		}
	}
}

// paths returns the paths of the arguments of a @RequestMapping: its only value, or the ones of value or path.
func (sp *spring) paths(args, class string) []string {
	var out []string
	for _, a := range splitArgs(args) {
		if k, v, ok := strings.Cut(a, "="); ok && !strings.ContainsAny(k, `"(`) {
			if k = strings.TrimSpace(k); k != "value" && k != "path" {
				continue
			}
			a = strings.TrimSpace(v)
		}
		if strings.HasPrefix(a, "{") {
			a = strings.TrimSuffix(strings.TrimPrefix(a, "{"), "}")
		}
		for _, expr := range splitArgs(a) {
			if p, ok := sp.value(expr, class, 0); ok {
				out = append(out, p)
			}
		}
	}
	return out
}

// value returns the text of an expression: literals and constants, joined with "+".
func (sp *spring) value(expr, class string, hops int) (string, bool) {
	if hops > maxHops {
		return "", false
	}
	var b strings.Builder
	for _, part := range strings.Split(expr, "+") {
		part = strings.TrimSpace(part)
		if s, ok := stringValue(part); ok {
			b.WriteString(s)
			continue
		}
		owner, name := class, part
		if i := strings.LastIndex(part, "."); i >= 0 {
			owner, name = part[:i], part[i+1:]
			owner = owner[strings.LastIndex(owner, ".")+1:]
		}
		next, ok := sp.constants[owner+"."+name]
		if !ok {
			return "", false
		}
		s, ok := sp.value(next, owner, hops+1)
		if !ok {
			return "", false
		}
		b.WriteString(s)
	}
	return b.String(), true
}

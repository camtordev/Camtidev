package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	nestClass  = regexp.MustCompile(`@Controller\(([^)]*)\)`)
	nestMethod = regexp.MustCompile(`@(Get|Post|Put|Patch|Delete)\(([^)]*)\)`)
	nestGuard  = regexp.MustCompile(`@(?:UseGuards|Roles|Auth)\(([^)]*)\)`)
	nestBody   = regexp.MustCompile(`@Body\([^)]*\)\s*\w+\s*:\s*(\w+)`)
	nestField  = regexp.MustCompile(`(?m)^\s*(?:public\s+|readonly\s+)*(\w+)([?!])?\s*:\s*[\w\[\]<>| ]+;`)
	nestPrefix = regexp.MustCompile(`setGlobalPrefix\(\s*['"]([^'"]+)`)
)

// readNest reads the controllers of NestJS and the rules of class-validator.
func readNest(t *tree) ([]Route, bool) {
	var out []Route
	found, prefix := false, ""
	for _, f := range t.with(".ts") {
		if m := nestPrefix.FindStringSubmatch(f.text); m != nil {
			prefix = m[1]
		}
	}
	for _, f := range t.with(".ts") {
		c := nestClass.FindStringSubmatchIndex(f.text)
		if c == nil {
			continue
		}
		found = true
		base := ""
		if s := strs(f.text[c[2]:c[3]]); len(s) > 0 {
			base = s[0]
		}
		class := strings.Index(f.text[c[1]:], "class ") + c[1]
		guards := nestGuards(f.text[max(0, c[0]-300):class])
		for _, m := range nestMethod.FindAllStringSubmatchIndex(f.text, -1) {
			p := ""
			if s := strs(f.text[m[4]:m[5]]); len(s) > 0 {
				p = s[0]
			}
			start := max(strings.LastIndexByte(f.text[:m[0]], '}'), strings.LastIndexByte(f.text[:m[0]], ';')) + 1
			r := Route{Method: strings.ToUpper(f.text[m[2]:m[3]]), Path: join(prefix, base, p), Ref: f.ref(m[0])}
			open := strings.IndexByte(f.text[m[1]:], '{')
			if open < 0 {
				continue
			}
			r.Guards = addAll(slices.Clone(guards), nestGuards(f.text[start:m[1]+open]))
			r.body = inside(f.text, m[1]+open)
			r.Codes = codesOf(r.body)
			if b := nestBody.FindStringSubmatch(f.text[m[1]:min(len(f.text), m[1]+600)]); b != nil {
				r.Fields = t.dto(f, b[1])
			}
			out = append(out, r)
		}
	}
	return out, found
}

func nestGuards(s string) []string {
	var out []string
	for _, m := range nestGuard.FindAllStringSubmatch(s, -1) {
		out = addAll(out, split(m[1]))
	}
	return out
}

var dtoRules = map[string]string{"IsNotEmpty": "required", "IsEmail": "email", "MinLength": "minLength",
	"MaxLength": "maxLength",
	"Min":       "min", "Max": "max", "Matches": "pattern", "IsUrl": "url"}

func (t *tree) dto(f *file, name string) []Field {
	g, _ := t.jsFrom(f, name)
	if g == nil {
		return nil
	}
	at := strings.Index(g.text, "class "+name)
	if at < 0 {
		return nil
	}
	open := strings.IndexByte(g.text[at:], '{')
	if open < 0 {
		return nil
	}
	body, from := inside(g.text, at+open), 0
	var out []Field
	for _, m := range nestField.FindAllStringSubmatchIndex(body, -1) {
		notes := body[from:max(from, m[2])]
		from = m[1]
		fd := Field{Name: body[m[2]:m[3]], Ref: g.ref(at + open + 1 + m[2])}
		for _, a := range annotation.FindAllStringSubmatchIndex(notes, -1) {
			kind := dtoRules[notes[a[2]:a[3]]]
			if kind == "" {
				continue
			}
			r := Rule{Type: kind, Ref: fd.Ref}
			args := split(inside(notes, a[1]))
			if len(args) > 0 && !strings.HasPrefix(args[0], "{") {
				r.Value = args[0]
			}
			if kw, _ := named(split(insideBrace(args))); kw["message"] != "" {
				r.Message, _ = str(kw["message"])
			}
			fd.Rules = append(fd.Rules, r)
		}
		out = append(out, fd)
	}
	return out
}

func insideBrace(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "{") {
			return inside(a, 0)
		}
	}
	return ""
}

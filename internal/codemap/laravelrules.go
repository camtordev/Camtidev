package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var phpEntry = regexp.MustCompile(`^\s*['"]([\w.*\-]+)['"]\s*=>\s*`)

// laravelFields reads ['name' => 'required|max:50', 'email' => ['required', 'email']] and its messages.
func laravelFields(list, messages, ref string) []Field {
	msgs := map[string]string{}
	if strings.HasPrefix(messages, "[") {
		for _, e := range split(inside(messages, 0)) {
			if m := phpEntry.FindStringSubmatchIndex(e); m != nil {
				msgs[e[m[2]:m[3]]], _ = str(e[m[1]:])
			}
		}
	}
	var out []Field
	for _, e := range split(inside(list, 0)) {
		m := phpEntry.FindStringSubmatchIndex(e)
		if m == nil || strings.Contains(e[m[2]:m[3]], "*") {
			continue
		}
		f := Field{Name: e[m[2]:m[3]], Ref: ref}
		f.Rules, f.Type = laravelRules(e[m[1]:], f.Name, msgs, ref)
		out = append(out, f)
	}
	return out
}

var minOfPassword = regexp.MustCompile(`^(?:\w+\\)*Password::(?:defaults\(|min\(\s*(\d+))`)

// x0 is the quote that starts a text, or something that no text starts with.
func x0(s string) string {
	if s != "" && quoteAt(s, 0) {
		return s[:1]
	}
	return "\x00"
}

func laravelRules(s, field string, msgs map[string]string, ref string) ([]Rule, string) {
	parts := []string{s}
	if strings.HasPrefix(s, "[") {
		parts = split(inside(s, 0))
	}
	var names []string
	for _, p := range parts {
		names = append(names, ruleNames(p)...)
	}
	number := slices.ContainsFunc(names, func(n string) bool { return n == "integer" || n == "numeric" })
	file := slices.ContainsFunc(names, func(n string) bool {
		return n == "image" || n == "file" ||
			strings.HasPrefix(n, "mimes")
	})
	list := slices.Contains(names, "array")
	kind := ""
	var out []Rule
	for _, n := range names {
		name, value, _ := strings.Cut(n, ":")
		msg := cmpOr(msgs[field+"."+name], msgs[name])
		for _, r := range laravelRule(name, value, field, number, file) {
			if list && strings.HasSuffix(r.Type, "Length") {
				r.Type = strings.TrimSuffix(r.Type, "Length") + "Items"
			}
			r.Message, r.Ref = msg, ref
			out = append(out, r)
		}
		kind = cmpOr(kind, map[string]string{"email": "email", "image": "file", "file": "file", "mimes": "file",
			"date":    "date",
			"integer": "number", "numeric": "number", "boolean": "checkbox"}[name])
	}
	return out, kind
}

// ruleNames writes one entry of a list of rules as "name:value": a text, a call or an object of rule.
func ruleNames(p string) []string {
	if v, ok := str(p); ok {
		return strings.Split(v, "|")
	}
	if x := strs(p); len(x) > 0 && strings.HasPrefix(p, x0(p)) && strings.HasSuffix(x[0],
		":") { // 'unique:'.User::class
		return []string{x[0]}
	}
	if m := minOfPassword.FindStringSubmatch(p); m != nil {
		return []string{"min:" + cmpOr(m[1], "8")}
	}
	if m := regexp.MustCompile(`^(?:new\s+)?\\?(?:\w+\\)*(?:Rule::)?(\w+)`).FindStringSubmatch(p); m != nil {
		return []string{strings.ToLower(m[1][:1]) + m[1][1:] + ":" + strings.Join(strs(p), ",")}
	}
	return nil
}

func laravelRule(name, value, field string, number, file bool) []Rule {
	size := func(low, high string) string {
		if number {
			return low
		}
		return high
	}
	switch name {
	case "required", "email", "url", "unique", "boolean", "image", "integer", "numeric", "date", "exists", "accepted":
		return []Rule{{Type: name, Value: map[bool]string{true: value}[name == "exists"]}}
	case "min":
		return []Rule{{Type: size("min", "minLength"), Value: value}}
	case "max":
		if file {
			return []Rule{{Type: "maxSize", Value: value + "KB"}}
		}
		return []Rule{{Type: size("max", "maxLength"), Value: value}}
	case "between":
		if a, b, ok := strings.Cut(value, ","); ok {
			return []Rule{{Type: size("min", "minLength"), Value: a}, {Type: size("max", "maxLength"), Value: b}}
		}
	case "confirmed":
		return []Rule{{Type: "equalTo", Value: field + "_confirmation"}}
	case "same":
		return []Rule{{Type: "equalTo", Value: value}}
	case "in":
		return []Rule{{Type: "in", Value: value}}
	case "regex":
		return []Rule{{Type: "pattern", Value: value}}
	case "mimes", "mimetypes":
		return []Rule{{Type: "accept", Value: value}}
	case "password", "current_password":
		return []Rule{{Type: "custom", Value: name}}
	}
	return nil
}

var (
	plainForm  = regexp.MustCompile(`(?i)<html|<body|<form|<!doctype`)
	pageStart  = regexp.MustCompile(`(?i)<html|<body|<!doctype`)
	phpSends   = regexp.MustCompile(`(?i)header\(\s*["']location|\bredirect\w*\(`)
	phpSession = regexp.MustCompile(`(?s)if\s*\(\s*!\s*isset\(\s*\$_SESSION\[[^{;]*[{;]?\s*header\(`)
	phpInclude = regexp.MustCompile(`(?:include|require)(?:_once)?\s*\(?\s*(?:__DIR__\s*\.\s*)?['"]([^'"]+\.php)['"]`)
	phpPost    = regexp.MustCompile(`\$_(POST|REQUEST)\[\s*['"](\w+)['"]\s*\]`)
)

// readPlainPHP reads the projects without a framework, where each file is a screen.
func readPlainPHP(t *tree) ([]Route, bool) {
	files := t.with(".php")
	if len(files) == 0 || slices.ContainsFunc(files, func(f *file) bool {
		return laravelUse.MatchString(f.text) || strings.Contains(f.text, "CodeIgniter") || strings.Contains(f.text,
			"Symfony\\")
	}) {
		return nil, false
	}
	included := t.phpIncluded(files)
	var out []Route
	for _, f := range files {
		if !included[f.path] {
			out = append(out, t.plainRoutes(f)...)
		}
	}
	return out, len(out) > 0
}

// phpIncluded are the files that others include: they are parts and not screens.
func (t *tree) phpIncluded(files []*file) map[string]bool {
	included := map[string]bool{}
	for _, f := range files {
		for _, m := range phpInclude.FindAllStringSubmatch(f.text, -1) {
			if g := t.find(f.path, strings.TrimLeft(m[1], "./")); g != nil {
				included[g.path] = true
			}
		}
	}
	return included
}

// drawsPage reports whether a file is a screen: it has the beginning of a page or a form, or it includes a part that
// has the beginning, such as layouts/header.php.
func (t *tree) drawsPage(f *file) bool {
	if plainForm.MatchString(f.text) {
		return true
	}
	for _, m := range phpInclude.FindAllStringSubmatch(f.text, -1) {
		if g := t.find(f.path, strings.TrimLeft(m[1], "./")); g != nil && pageStart.MatchString(g.text) {
			return true
		}
	}
	return false
}

// phpGuard is what decides who sees a file: its own check of the session or a function of the project, called at the
// beginning, that looks at the session and sends away whoever cannot see it.
func (t *tree) phpGuard(f *file) []string {
	if phpSession.MatchString(f.text) {
		return []string{"session"}
	}
	for _, m := range calledName.FindAllStringSubmatchIndex(f.text[:min(len(f.text), 600)], -1) {
		for _, body := range t.functions()[f.text[m[2]:m[3]]] {
			if phpSends.MatchString(body) && strings.Contains(strings.ToLower(body), "session") {
				if end := closing(f.text, m[1]-1); end > 0 {
					return []string{f.text[m[2] : end+1]}
				}
			}
		}
	}
	return nil
}

// plainRoutes are the screen of a file and what it receives, when it has one or the other.
func (t *tree) plainRoutes(f *file) []Route {
	page, post := t.drawsPage(f), phpPost.MatchString(f.text)
	if !page && !post {
		if len(effects(f.text)) == 0 {
			return nil
		}
		// It draws nothing and receives no form: an order that a link gives, such as delete_product.php?id=3.
		return []Route{{Method: "GET", Path: "/" + f.path, Ref: f.ref(0), Guards: t.phpGuard(f), body: f.text}}
	}
	r := Route{Method: "GET", Path: "/" + f.path, Page: true, Ref: f.ref(0), views: []string{f.path}, body: f.text}
	r.Guards = t.phpGuard(f)
	var out []Route
	if page {
		out = append(out, r)
	}
	if post {
		r.Method, r.Page, r.views = "POST", false, nil
		for _, m := range phpPost.FindAllStringSubmatch(f.text, -1) {
			r.Fields = mergeFields(r.Fields, []Field{{Name: m[2], Ref: r.Ref}})
		}
		out = append(out, r)
	}
	return out
}

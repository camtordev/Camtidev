package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	callName  = regexp.MustCompile(`(?:route|url_for|path|url|reverse|\{%\s*url)\s*\(?\s*['"]([\w.:\-]+)['"]`)
	railsName = regexp.MustCompile(`^(\w+)_(?:path|url)$`)
	apiCall   = regexp.MustCompile(
		"(?:\\.|\\b)(?:(post|put|patch|delete)(?:<[^>]*>)?\\(\\s*|(?:fetch|axios|request|\\$fetch|" +
			"useFetch)\\(\\s*)([`'\"][^`'\"]+[`'\"])([^;]{0,200})")
	methodOpt = regexp.MustCompile(`method:\s*['"](\w+)`)
)

// linker joins each screen with what the server does when its forms are sent.
type linker struct {
	t      *tree
	routes []Route
	byName map[string]int
	byKey  map[string]int
}

func link(t *tree, m *Map) {
	l := &linker{t: t, routes: m.Routes, byName: map[string]int{}, byKey: map[string]int{}}
	for i, r := range m.Routes {
		key := r.Method + " " + shape(r.Path)
		if _, ok := l.byKey[key]; !ok {
			l.byKey[key] = i
		}
		if r.Name != "" {
			if _, ok := l.byName[r.Method+" "+r.Name]; !ok {
				l.byName[r.Method+" "+r.Name] = i
			}
		}
	}
	for i := range m.Routes {
		if r := &m.Routes[i]; r.Page {
			l.screen(r)
			l.links(r)
		}
	}
	for i := range m.Routes {
		r := &m.Routes[i]
		var then []string
		for _, x := range r.Then {
			if p := l.target(x); p != "" {
				then = addAll(then, []string{p})
			}
		}
		r.Then = then
		r.Fields = slices.DeleteFunc(r.Fields, func(f Field) bool {
			return strings.HasPrefix(f.Type, "model:") ||
				f.Type == "hidden"
		})
	}
}

// target turns the name of a route or a path into the path; empty when it is neither.
func (l *linker) target(s string) string {
	if m := railsName.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	for _, k := range []string{"GET ", "POST ", "PATCH ", "PUT ", "DELETE "} {
		if i, ok := l.byName[k+s]; ok {
			return l.routes[i].Path
		}
	}
	if strings.HasPrefix(s, "/") {
		return cleanPath(concretePath(s))
	}
	return ""
}

// screen gives to a screen its fields with the rules of the server, and to each form the route that it calls.
func (l *linker) screen(r *Route) {
	handler := r.Fields // What the function or the class of the screen says.
	var shown []Field
	matched := false
	for i := range r.Forms {
		fields, sent := l.form(r, &r.Forms[i], handler)
		shown = mergeFields(shown, fields)
		matched = matched || sent
	}
	if !r.opened && (len(shown) == 0 || r.views == nil && !matched) {
		// The template does not say the fields: a component made them, or a class of the server did.
		shown = l.fromCalls(r, shown)
	}
	r.Fields = mergeFields(shown, visible(handler))
}

// form joins a form with the route that it calls. It returns the fields that the form shows, and whether the server
// has something that receives it.
func (l *linker) form(r *Route, f *Form, handler []Field) ([]Field, bool) {
	f.Ref, _, _ = strings.Cut(f.Ref, "@")
	if f.Method == "" && f.Action == "" &&
		!r.opened { // A script sends it: only a call that the server answers is sure.
		f.Method, f.Action = l.called(r)
		if f.Method == "" {
			f.Fields = enrich(f.Fields, handler)
			return f.Fields, false
		}
	}
	f.Method = cmpOr(f.Method, "GET")
	f.Action = l.action(r, f)
	if f.Action == "" {
		f.Method = ""
		return enrich(f.Fields, handler), false
	}
	matched := false
	k, ok := l.byKey[f.Method+" "+shape(f.Action)]
	if !ok && f.Method != "GET" {
		k, ok = l.anyWrite(f.Action)
	}
	if ok && !l.routes[k].Page {
		f.Fields = enrich(f.Fields, l.routes[k].Fields)
		matched = true
	}
	if f.Method == "GET" { // A search asks nothing of what the model demands.
		f.Fields = enrich(f.Fields, visible(handler))
	} else {
		f.Fields = enrich(f.Fields, handler)
	}
	return f.Fields, matched
}

// fromCalls adds what the calls of a client screen say about its fields.
func (l *linker) fromCalls(r *Route, shown []Field) []Field {
	for _, x := range l.pairs(r) {
		shown = enrich(shown, x.Fields)
		if len(shown) == 0 && len(r.views) > 0 { // A component whose inputs are not known says nothing about them.
			shown = mergeFields(shown, visible(x.Fields))
		}
	}
	return shown
}

// visible leaves out what only a model says, which the screen may not ask.
func visible(fs []Field) []Field {
	return slices.DeleteFunc(slices.Clone(fs), func(f Field) bool { return strings.HasPrefix(f.Type, "model:") })
}

// enrich adds rules to the fields that are already there, and never a new field.
func enrich(fs, with []Field) []Field {
	for i := range fs {
		for _, w := range with {
			if sameName(fs[i].Name, w.Name) {
				w.Type = strings.TrimPrefix(w.Type, "model:")
				fs = mergeFields(fs, []Field{{Name: fs[i].Name, Label: w.Label, Type: w.Type, Options: w.Options,
					Rules: w.Rules}})
			}
		}
	}
	return fs
}

// action resolves the action of a form: a path, the name of a route, a model of Rails or nothing, which is the same
// screen.
func (l *linker) action(r *Route, f *Form) string {
	a := strings.TrimSpace(unbrace(f.Action))
	if p := l.namedCall(r, f.Action); p != "" {
		return p
	}
	if m, ok := strings.CutPrefix(a, "model:"); ok {
		return l.railsAction(r, f, m)
	}
	if p := l.target(a); p != "" && !strings.HasPrefix(a, "/") {
		return p
	}
	if railsName.MatchString(a) { // The name of a route that is not in the project, such as one of a library.
		return ""
	}
	return addressFrom(r.Path, a)
}

// namedCall is the path of an action written as a call with the name of a route, such as url_for('.new').
func (l *linker) namedCall(r *Route, action string) string {
	m := callName.FindStringSubmatch(action)
	if m == nil {
		return ""
	}
	name := m[1]
	if strings.HasPrefix(name, ".") {
		name = strings.SplitN(r.Name, ".", 2)[0] + name
	}
	return l.target(name)
}

// addressFrom is the path where an address written in the screen at from leads.
func addressFrom(from, a string) string {
	if in, ok := strings.CutPrefix(a, "@{"); ok { // Thymeleaf writes @{/items/{id}(id=${x.id})}.
		a, _, _ = strings.Cut(strings.TrimSuffix(in, "}"), "(")
	}
	switch p := concretePath(a); {
	case p == "" || strings.HasPrefix(a, "?") || strings.HasPrefix(p, "http") || strings.HasPrefix(a, "#"):
		return from
	case strings.HasPrefix(p, "/"):
		return cleanPath(p)
	case strings.HasPrefix(p, "{id}/"):
		return cleanPath(strings.TrimPrefix(p, "{id}"))
	case strings.HasPrefix(p, "{id}"), varying.MatchString(p):
		return from
	default:
		return cleanPath(path.Join(path.Dir(from), p))
	}
}

// called is the first call of a client screen that a route of the server answers.
func (l *linker) called(r *Route) (method, p string) {
	for _, s := range l.sends(r) {
		m, p, _ := strings.Cut(s, " ")
		for _, x := range []string{p, "/api" + p} {
			if _, ok := l.byKey[m+" "+shape(x)]; ok {
				return m, cleanPath(x)
			}
			if i, ok := l.anyWrite(x); ok { // A form with a file sends POST and says the real method inside.
				return l.routes[i].Method, cleanPath(x)
			}
		}
		if found := l.bySuffix(m, p); found != "" {
			return m, found
		}
	}
	return "", ""
}

// bySuffix is the only route that ends as the call: the base of the address, such as ${API}/v1, is not in the call.
func (l *linker) bySuffix(method, p string) string {
	found := ""
	for _, x := range l.routes {
		if x.Method == method && strings.HasSuffix(shape(x.Path), shape(p)) && strings.Count(p, "/") > 1 {
			if found != "" {
				return ""
			}
			found = x.Path
		}
	}
	return found
}

func (l *linker) railsAction(r *Route, f *Form, model string) string {
	if strings.HasSuffix(r.Path, "/edit") {
		f.Method = "PATCH"
		return strings.TrimSuffix(r.Path, "/edit")
	}
	for _, x := range l.routes {
		if x.Method == "POST" && strings.HasSuffix(x.Handler, "#create") &&
			singular(path.Base(strings.SplitN(x.Handler, "#", 2)[0])) == model {
			return x.Path
		}
	}
	return r.Path
}

func (l *linker) anyWrite(p string) (int, bool) {
	for _, m := range []string{"POST", "PUT", "PATCH"} {
		if i, ok := l.byKey[m+" "+shape(p)]; ok {
			return i, true
		}
	}
	return 0, false
}

// sends are the calls that a client screen makes to change something, as "POST /api/users".
func (l *linker) sends(r *Route) []string {
	if len(r.views) > 0 && !strings.Contains(r.body, "nertia") {
		return nil
	}
	var out []string
	for _, m := range apiCall.FindAllStringSubmatch(r.body, -1) {
		method := strings.ToUpper(m[1])
		if x := methodOpt.FindStringSubmatch(m[3]); method == "" && x != nil {
			method = strings.ToUpper(x[1])
		}
		p, _ := str(m[2])
		if i := strings.Index(p, "/"); method != "" && method != "GET" && i >= 0 {
			p = regexp.MustCompile(`^(?:https?://[^/]+|\$\{[^}]*\})`).ReplaceAllString(p, "")
			out = append(out, method+" "+cleanPath(concretePath(p)))
		}
	}
	return out
}

// pairs are the routes that receive what a screen sends, by the custom of every framework: /x/create sends to /x.
func (l *linker) pairs(r *Route) []Route {
	var out []Route
	add := func(method, p string) {
		if i, ok := l.byKey[method+" "+shape(p)]; ok {
			out = append(out, l.routes[i])
		}
	}
	for _, s := range l.sends(r) {
		m, p, _ := strings.Cut(s, " ")
		add(m, p)
		add(m, "/api"+p)
	}
	add("POST", r.Path)
	base := path.Dir(r.Path)
	switch path.Base(r.Path) {
	case "create", "new", "add":
		add("POST", base)
	case "edit", "update":
		for _, m := range []string{"PUT", "PATCH", "POST"} {
			add(m, base)
		}
	}
	return out
}

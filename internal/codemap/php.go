package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	laravelUse  = regexp.MustCompile(`\bRoute::\w+\(`)
	laravelCall = regexp.MustCompile(`\bRoute::`)
	chainCall   = regexp.MustCompile(`^\s*(?:->|::|\.)?\s*(\w+)\s*\(`)
	phpFunc     = `(?m)\bfunction\s+&?%s\s*\(`
	phpView     = regexp.MustCompile(`\b(?:view|Inertia::render|inertia|View::make)\(\s*['"]([\w./:\-]+)['"]`)
	phpValidate = regexp.MustCompile(`(?:validate|validateWithBag|Validator::make)\(`)
	phpRedirect = regexp.MustCompile(`redirect\(\s*(?:route\()?\s*['"]([^'"]+)|->route\(\s*['"]([^'"]+)|` +
		`Redirect::route\(\s*['"]([^'"]+)|to_route\(\s*['"]([^'"]+)`)
	phpRequest  = regexp.MustCompile(`(\w*Request)\s+\$`)
	phpRules    = regexp.MustCompile(`function\s+rules\s*\(`)
	phpMessages = regexp.MustCompile(`function\s+messages\s*\(`)
)

// scope is what the groups around a route add to it.
type scope struct {
	prefix, name, controller string
	guards                   []string
}

func readLaravel(t *tree) ([]Route, bool) {
	var out []Route
	found := false
	for _, f := range t.with(".php") {
		if !strings.Contains("/"+f.path, "/routes/") || !laravelUse.MatchString(f.text) || strings.HasSuffix(f.path,
			"console.php") {
			continue
		}
		found = true
		s := scope{}
		if strings.HasSuffix(f.path, "/api.php") {
			s.prefix = "api"
		}
		out = append(out, t.laravelRegion(f, 0, len(f.text), s)...)
	}
	return out, found
}

type chained struct {
	name string
	args string
	off  int
}

// chain reads Route::a(...)->b(...)->c(...) and returns its calls and where it ends.
func chain(s string, at int) ([]chained, int) {
	var out []chained
	for {
		m := chainCall.FindStringSubmatchIndex(s[at:])
		if m == nil {
			return out, at
		}
		open := at + m[1] - 1
		end := closing(s, open)
		if end < 0 {
			return out, at + 1
		}
		out = append(out, chained{s[at+m[2] : at+m[3]], s[open+1 : end], open + 1})
		at = end + 1
	}
}

func (t *tree) laravelRegion(f *file, from, to int, sc scope) []Route {
	var out []Route
	for at := from; at < to; {
		m := laravelCall.FindStringIndex(f.text[at:to])
		if m == nil {
			break
		}
		calls, end := chain(f.text, at+m[1])
		if len(calls) == 0 {
			at += m[1]
			continue
		}
		out = append(out, t.laravelChain(f, calls, sc, at+m[0])...)
		at = end
	}
	return out
}

func (t *tree) laravelChain(f *file, calls []chained, sc scope, off int) []Route {
	sc.guards = slices.Clone(sc.guards)
	var without []string
	var verb *chained
	name := ""
	for i, c := range calls {
		args := split(c.args)
		first := ""
		if len(args) > 0 {
			first, _ = str(args[0])
		}
		switch c.name {
		case "middleware":
			sc.guards = addAll(sc.guards, middlewares(c.args))
		case "withoutMiddleware":
			without = strs(c.args)
		case "prefix":
			sc.prefix = join(sc.prefix, first)
		case "controller":
			sc.controller = className(c.args)
		case "name", "as":
			if verb == nil && calls[len(calls)-1].name == "group" {
				sc.name += first
			} else {
				name = first
			}
		case "group":
			if len(args) == 2 { // Route::group(['prefix' => 'x'], function () { ... })
				kw, _ := named(split(inside(args[0], strings.IndexByte(args[0], '['))))
				p, _ := str(kw["prefix"])
				sc.prefix = join(sc.prefix, p)
				sc.guards = addAll(sc.guards, middlewares(kw["middleware"]))
				as, _ := str(kw["as"])
				sc.name += as
			}
			return t.laravelRegion(f, c.off, c.off+len(c.args), sc)
		case "get", "post", "put", "patch", "delete", "any", "match", "view", "resource", "apiResource", "resources",
			"livewire":
			verb = &calls[i]
		}
	}
	if verb == nil {
		return nil
	}
	sc.guards = slices.DeleteFunc(sc.guards, func(g string) bool { return slices.Contains(without, g) })
	return t.laravelRoutes(f, *verb, calls, sc, name, f.ref(off))
}

func middlewares(s string) []string {
	out := strs(s)
	for _, c := range regexp.MustCompile(`(\w+)::class`).FindAllStringSubmatch(s, -1) {
		out = append(out, c[1])
	}
	return slices.DeleteFunc(out, func(m string) bool {
		return m == "web" || m == "api" || strings.HasPrefix(m, "throttle") || m == "signed"
	})
}

var classRef = regexp.MustCompile(`(\w+)::class`)

func className(s string) string {
	if m := classRef.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func (t *tree) laravelRoutes(f *file, v chained, calls []chained, sc scope, name, ref string) []Route {
	args := split(v.args)
	methods := []string{strings.ToUpper(v.name)}
	switch v.name {
	case "resource", "apiResource":
		return t.laravelResource(f, v, calls, sc, ref)
	case "match":
		if len(args) < 3 {
			return nil
		}
		methods, args = strs(strings.ToUpper(args[0])), args[1:]
	case "any":
		methods = []string{"GET", "POST"}
	case "view", "livewire":
		methods = []string{"GET"}
	}
	if len(args) < 2 {
		return nil
	}
	p, ok := str(args[0])
	if !ok {
		return nil
	}
	var out []Route
	for _, m := range methods {
		r := Route{Method: m, Path: join(sc.prefix, p), Ref: ref, Guards: sc.guards}
		if name != "" {
			r.Name = sc.name + name
		}
		if v.name == "view" {
			s, _ := str(args[1])
			r.Page, r.views = true, []string{strings.ReplaceAll(s, ".", "/")}
		} else {
			t.phpHandler(&r, f, args[1], sc.controller)
		}
		out = append(out, r)
	}
	return out
}

var resourceActions = [][3]string{{"index", "GET", ""}, {"create", "GET", "/create"}, {"store", "POST", ""},
	{"show", "GET", "/{id}"}, {"edit", "GET", "/{id}/edit"}, {"update", "PUT", "/{id}"}, {"destroy", "DELETE", "/{id}"}}

func (t *tree) laravelResource(f *file, v chained, calls []chained, sc scope, ref string) []Route {
	args := split(v.args)
	if len(args) < 2 {
		return nil
	}
	p, _ := str(args[0])
	var only, except []string
	for _, c := range calls {
		switch c.name {
		case "only":
			only = strs(c.args)
		case "except":
			except = strs(c.args)
		}
	}
	if len(args) > 2 {
		kw, _ := named(split(inside(args[2], 0)))
		only, except = append(only, strs(kw["only"])...), append(except, strs(kw["except"])...)
	}
	if v.name == "apiResource" {
		except = append(except, "create", "edit")
	}
	var out []Route
	for _, a := range resourceActions {
		if (len(only) > 0 && !slices.Contains(only, a[0])) || slices.Contains(except, a[0]) {
			continue
		}
		r := Route{Method: a[1], Path: join(sc.prefix, strings.ReplaceAll(p, ".", "/{parent}/"), a[2]), Ref: ref,
			Name: sc.name + p + "." + a[0], Guards: sc.guards}
		t.phpHandler(&r, f, "["+args[1]+", '"+a[0]+"']", "")
		if r.body != "" || t.phpClass(f, className(args[1])) == nil {
			out = append(out, r)
		}
	}
	return out
}

// phpClass finds the file of a class by its name.
func (t *tree) phpClass(near *file, name string) *file {
	if name == "" {
		return nil
	}
	return t.find(near.path, name+".php")
}

// phpHandler reads the function that answers a route: a closure, [Controller::class, 'method'] or 'Controller@method'.
func (t *tree) phpHandler(r *Route, f *file, arg, controller string) {
	class, method := className(arg), "__invoke"
	if s := strs(arg); len(s) > 0 && !strings.Contains(arg, "function") && !strings.Contains(arg, "fn") {
		method = s[len(s)-1]
		if c, m, ok := strings.Cut(method, "@"); ok {
			class, method = c[strings.LastIndexByte(c, '\\')+1:], m
		}
	}
	class = cmpOr(class, controller)
	if class == "" {
		t.phpBody(r, f, arg, "")
		return
	}
	r.Handler = class + "@" + method
	g := t.phpClass(f, class)
	if g == nil {
		r.Page = r.Method == "GET"
		return
	}
	body, params, off := phpMethod(g, method)
	if body == "" && method == "__invoke" { // A Livewire component is a page by itself.
		body, params, off = g.text, "", 0
	}
	if off > 0 {
		r.Ref = g.ref(off)
	}
	r.Guards = addAll(slices.Clone(r.Guards), constructorGuards(g, method))
	t.phpBody(r, g, body, params)
}

func phpMethod(f *file, name string) (body, params string, off int) {
	re := regexp.MustCompile(strings.Replace(phpFunc, "%s", regexp.QuoteMeta(name), 1))
	m := re.FindStringIndex(f.text)
	if m == nil {
		return "", "", 0
	}
	params = inside(f.text, m[1]-1)
	end := closing(f.text, m[1]-1)
	if end < 0 {
		return "", "", 0
	}
	open := strings.IndexByte(f.text[end:], '{')
	return inside(f.text, end+open), params, m[0]
}

var constructorGuard = regexp.MustCompile(`\$this->middleware\(([^;]*);`)

// constructorGuards reads $this->middleware('auth')->only('edit').
func constructorGuards(f *file, method string) []string {
	var out []string
	for _, m := range constructorGuard.FindAllStringSubmatch(f.text, -1) {
		head, tail, _ := strings.Cut(m[1], ")")
		if strings.Contains(tail, "->only") && !slices.Contains(strs(tail), method) ||
			strings.Contains(tail, "->except") && slices.Contains(strs(tail), method) {
			continue
		}
		out = append(out, middlewares(head)...)
	}
	return out
}

func (t *tree) phpBody(r *Route, f *file, body, params string) {
	r.body = body
	for _, m := range phpView.FindAllStringSubmatch(body, -1) {
		r.views = addAll(r.views, []string{strings.ReplaceAll(m[1], ".", "/")})
	}
	for _, m := range phpValidate.FindAllStringIndex(body, -1) {
		args := split(inside(body, m[1]-1))
		i := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "[") })
		if i >= 0 {
			msgs := ""
			if i+1 < len(args) {
				msgs = args[i+1]
			}
			r.Fields = mergeFields(r.Fields, laravelFields(args[i], msgs, placeOf(f, args[i], r.Ref)))
		}
	}
	for _, m := range phpRequest.FindAllStringSubmatch(params, -1) {
		if g := t.phpClass(f, m[1]); g != nil && m[1] != "Request" {
			r.Fields = mergeFields(r.Fields, formRequest(g))
		}
	}
	for _, m := range phpRedirect.FindAllStringSubmatch(body, -1) {
		r.Then = addAll(r.Then, []string{m[1] + m[2] + m[3] + m[4]})
	}
	r.Codes = codesOf(body)
	r.redirects = len(r.Then) > 0 || strings.Contains(body, "redirect(") || strings.Contains(body, "back(")
	r.Page = r.Method == "GET" && (len(r.views) > 0 || strings.Contains(body, "view("))
}

// placeOf is the line where a part of a function is written.
func placeOf(f *file, part, ref string) string {
	if i := strings.Index(f.text, part); i >= 0 {
		return f.ref(i)
	}
	return ref
}

func formRequest(f *file) []Field {
	list := func(re *regexp.Regexp) (string, int) {
		m := re.FindStringIndex(f.text)
		if m == nil {
			return "", 0
		}
		i := strings.Index(f.text[m[1]:], "return")
		if i < 0 {
			return "", 0
		}
		j := strings.IndexByte(f.text[m[1]+i:], '[')
		if j < 0 {
			return "", 0
		}
		return "[" + inside(f.text, m[1]+i+j) + "]", m[0]
	}
	rules, off := list(phpRules)
	msgs, _ := list(phpMessages)
	return laravelFields(rules, msgs, f.ref(off))
}

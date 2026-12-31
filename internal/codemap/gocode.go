package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	goServer = regexp.MustCompile(
		`"(?:github\.com/(?:gin-gonic/gin|labstack/echo[^"]*|gofiber/fiber[^"]*|go-chi/chi[^"]*|` +
			`gorilla/mux)|net/http)"`)
	goGroup = regexp.MustCompile(`(\w+)\s*:?=\s*(\w+)\.(?:Group|PathPrefix)\(\s*"([^"]*)"`)
	goRoute = regexp.MustCompile(
		`\b(\w+)\.(GET|POST|PUT|PATCH|DELETE|Get|Post|Put|Patch|Delete|HandleFunc|Handle|Any)\(`)
	goFunc = regexp.MustCompile(`(?m)^func\s+(?:\([^)]*\)\s*)?(\w+)\s*\(`)
	goUse  = regexp.MustCompile(`\b(\w+)\.Use\(`)
	goCall = regexp.MustCompile(`\b(?:\w+\.)?(\w+)\(`)
	goTag  = regexp.MustCompile("(?:form|json):\"(\\w+)[^\"]*\"\\s+binding:\"([^\"]+)\"")
	goHTML = regexp.MustCompile(`\.(?:HTML|Render)\([^"]*"([^"]+)"`)
)

// goScope is what a function knows of its routers: the prefix of each variable.
type goScope struct {
	prefix map[string]string
	guards map[string][]string
}

type goReader struct {
	t     *tree
	funcs map[string][2]string // funcs are the parameters and the body of each function.
	at    map[string]*file
	off   map[string]int
	out   []Route
}

func readGo(t *tree) ([]Route, bool) {
	files := t.with(".go")
	if !slices.ContainsFunc(files, func(f *file) bool {
		return goServer.MatchString(f.text) &&
			goRoute.MatchString(f.text)
	}) {
		return nil, false
	}
	r := &goReader{t: t, funcs: map[string][2]string{}, at: map[string]*file{}, off: map[string]int{}}
	for _, f := range files {
		for _, m := range goFunc.FindAllStringSubmatchIndex(f.text, -1) {
			name, end := f.text[m[2]:m[3]], closing(f.text, m[1]-1)
			if end < 0 {
				continue
			}
			open := strings.IndexByte(f.text[end:], '{')
			if open < 0 {
				continue
			}
			r.funcs[name] = [2]string{inside(f.text, m[1]-1), inside(f.text, end+open)}
			r.at[name], r.off[name] = f, end+open+1
		}
	}
	called := map[string]bool{}
	for _, b := range r.funcs {
		for _, m := range goCall.FindAllStringSubmatch(b[1], -1) {
			called[m[1]] = true
		}
	}
	for _, n := range slices.Sorted(goNames(r.funcs)) {
		if !called[n] && !strings.HasPrefix(n, "Test") {
			r.walk(n, goScope{map[string]string{}, map[string][]string{}}, 0)
		}
	}
	return r.out, true
}

func goNames(m map[string][2]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// walk reads a function in the order of its lines, because a group changes when Use is called on it.
func (r *goReader) walk(name string, s goScope, depth int) {
	if depth > 5 {
		return
	}
	body, f := r.funcs[name][1], r.at[name]
	type event struct {
		at   int
		kind string
		m    []int
	}
	var evs []event
	for kind, re := range map[string]*regexp.Regexp{"group": goGroup, "route": goRoute, "use": goUse, "call": goCall} {
		for _, m := range re.FindAllStringSubmatchIndex(body, -1) {
			evs = append(evs, event{m[0], kind, m})
		}
	}
	slices.SortFunc(evs, func(a, b event) int { return a.at - b.at })
	for _, e := range evs {
		m := e.m
		first := body[m[2]:m[3]]
		switch e.kind {
		case "group":
			parent := body[m[4]:m[5]]
			s.prefix[first] = s.prefix[parent] + "/" + body[m[6]:m[7]]
			s.guards[first] = slices.Clone(s.guards[parent])
		case "use":
			s.guards[first] = addAll(slices.Clone(s.guards[first]), guardNames(split(inside(body, m[1]-1))...))
		case "route":
			r.route(f, r.off[name]+m[0], first, body[m[4]:m[5]], split(inside(body, m[1]-1)), s)
		case "call":
			r.enter(first, split(inside(body, m[1]-1)), s, depth)
		}
	}
}

var goInline = regexp.MustCompile(`^(\w+)\.Group\(\s*"([^"]*)"`)

// enter follows a call that passes a router, such as users.Register(v1.Group("/users")).
func (r *goReader) enter(name string, args []string, s goScope, depth int) {
	fn, ok := r.funcs[name]
	if !ok {
		return
	}
	next := goScope{map[string]string{}, map[string][]string{}}
	params := split(fn[0])
	for i, a := range args {
		if i >= len(params) {
			break
		}
		p := strings.Fields(params[i])
		if len(p) == 0 {
			continue
		}
		if m := goInline.FindStringSubmatch(a); m != nil {
			next.prefix[p[0]], next.guards[p[0]] = s.prefix[m[1]]+"/"+m[2], slices.Clone(s.guards[m[1]])
		} else if v, known := s.prefix[a]; known {
			next.prefix[p[0]], next.guards[p[0]] = v, slices.Clone(s.guards[a])
		}
	}
	if goRoute.MatchString(fn[1]) || goGroup.MatchString(fn[1]) || len(next.prefix) > 0 {
		r.walk(name, next, depth+1)
	}
}

func (r *goReader) route(f *file, off int, on, verb string, args []string, s goScope) {
	if len(args) < 2 {
		return
	}
	p, ok := str(args[0])
	if !ok || (p != "" && !strings.Contains(p, "/")) || strings.Contains(p, "*") {
		return
	}
	verb = strings.ToUpper(verb)
	if strings.HasPrefix(verb, "HANDLE") || verb == "ANY" {
		verb = "GET"
		if m, rest, ok := strings.Cut(p, " "); ok {
			verb, p = m, rest
		}
	}
	h := args[len(args)-1]
	x := Route{Method: verb, Path: s.prefix[on] + "/" + p, Ref: f.ref(off), Handler: h[strings.LastIndexByte(h, '.')+
		1:]}
	x.Guards = addAll(slices.Clone(s.guards[on]), guardNames(args[1:len(args)-1]...))
	x.body = h
	if fn, ok := r.funcs[x.Handler]; ok {
		x.body = fn[1]
	} else if strings.HasPrefix(h, "func") {
		x.Handler = ""
	}
	x.Codes = codesOf(x.body)
	for _, m := range goHTML.FindAllStringSubmatch(x.body, -1) {
		x.views = addAll(x.views, []string{m[1]})
	}
	x.Page = verb == "GET" && len(x.views) > 0
	x.Fields = goFields(x.body, f.ref(off))
	r.out = append(r.out, x)
}

func goFields(body, ref string) []Field {
	var out []Field
	for _, m := range goTag.FindAllStringSubmatch(body, -1) {
		f := Field{Name: m[1], Ref: ref}
		for _, x := range strings.Split(m[2], ",") {
			k, v, _ := strings.Cut(x, "=")
			switch k {
			case "required", "email", "url":
				f.Rules = append(f.Rules, Rule{Type: k, Ref: ref})
			case "min", "max":
				f.Rules = append(f.Rules, Rule{Type: k + "Length", Value: v, Ref: ref})
			case "eqfield":
				f.Rules = append(f.Rules, Rule{Type: "equalTo", Value: v, Ref: ref})
			}
		}
		out = append(out, f)
	}
	return out
}

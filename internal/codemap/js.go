package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	jsServer = regexp.MustCompile(
		`['"](?:express|fastify|koa-router|@koa/router|hono|restify|express-promise-router|polka)['"]`)
	jsRouter = regexp.MustCompile(
		`(?m)\b(\w+)(?:\s*:\s*[\w.]+)?\s*=\s*(?:new\s+)?(?:express|fastify|Fastify|Router|` +
			`express\.Router|\w+\.Router|\w*Router|Hono|polka|restify\.createServer|` +
			`require\(['"]express['"]\)(?:\.Router)?)\s*\(`)
	jsRoute  = regexp.MustCompile(`\b(\w+)\s*\.\s*(get|post|put|patch|delete|del|all|use|route|group)\s*\(`)
	jsParam  = regexp.MustCompile(`(?:function\s*\w*\s*\(|\(|=\s*)\s*(app|router|server|fastify|api)\b`)
	jsImport = regexp.MustCompile(
		`(?m)(?:import\s+(?:\*\s+as\s+)?([\w$]+)?\s*,?\s*(?:\{([^}]*)\})?\s*from\s*|(?:const|let|` +
			`var)\s+(?:([\w$]+)|\{([^}]*)\})\s*=\s*(?:await\s+)?(?:require|import)\s*\(\s*)['"]([^'"]+)['"]`)
	jsRender   = regexp.MustCompile(`\.(?:render|view|sendFile)\(`)
	jsRedirect = regexp.MustCompile("redirect\\(\\s*(?:\\d+\\s*,\\s*)?([`'\"][^`'\"]*[`'\"])?")
	jsGuard    = regexp.MustCompile(
		`(?i)auth|login|logged|guard|protect|admin|role|permission|ensure|require|verify|jwt|session|` +
			`guest|private|isuser|owner`)
	jsNotGuard = regexp.MustCompile(`(?i)limit|upload|multer|csrf|valid|parser|handler|controller|passport\.initialize`)
	jsWord     = regexp.MustCompile(`^[\w$.]+$`)
)

// mounted is a router with the prefixes where it hangs.
type mounted struct {
	prefix string
	guards []string
}

type jsProject struct {
	t      *tree
	files  []*file
	mounts map[string][]mounted // mounts are by the file of the router.
}

func readExpress(t *tree) ([]Route, bool) {
	files := t.with(".js", ".ts", ".mjs", ".cjs")
	if !slices.ContainsFunc(files, func(f *file) bool { return jsServer.MatchString(f.text) }) {
		return nil, false
	}
	p := &jsProject{t: t, files: files, mounts: map[string][]mounted{}}
	for range 4 { // A router can hang from another one that hangs from the app.
		p.mount()
	}
	var out []Route
	for _, f := range files {
		out = append(out, p.routes(f)...)
	}
	return out, true
}

var newRouter = regexp.MustCompile(`(?:\b(\w+)\s*=\s*|default\s+|exports\s*=\s*)(?:express\.)?Router\(\s*\)`)

// serverVars are the names of a file that hold an app or a router.
func serverVars(f *file) map[string]bool {
	out := map[string]bool{}
	for _, m := range jsRouter.FindAllStringSubmatch(f.text, -1) {
		out[m[1]] = true
	}
	for _, m := range jsParam.FindAllStringSubmatch(f.text, -1) {
		out[m[1]] = true
	}
	return out
}

// jsCall is app.get('/x', a, b) or one link of app.route('/x').get(a).
type jsCall struct {
	on, verb, path string
	args           []string
	off            int
}

func jsCalls(f *file) []jsCall {
	vars := serverVars(f)
	out := newRouterCalls(f)
	for _, m := range jsRoute.FindAllStringSubmatchIndex(f.text, -1) {
		if c := (jsCall{on: f.text[m[2]:m[3]], verb: f.text[m[4]:m[5]], off: m[0]}); vars[c.on] {
			out = append(out, routeCalls(f, c, m[1]-1)...)
		}
	}
	return out
}

// newRouterCalls are the calls chained to a router where it is made: const api = Router().use('/x', x).
func newRouterCalls(f *file) []jsCall {
	var out []jsCall
	for _, m := range newRouter.FindAllStringSubmatchIndex(f.text, -1) {
		on := ""
		if m[2] >= 0 {
			on = f.text[m[2]:m[3]]
		}
		calls, _ := chain(f.text, m[1])
		for _, x := range calls {
			args := split(x.args)
			if len(args) == 0 {
				continue
			}
			p, ok := str(args[0])
			if ok {
				args = args[1:]
			}
			out = append(out, jsCall{on: on, verb: x.name, path: p, args: args, off: x.off})
		}
	}
	return out
}

// routeCalls completes the call c, whose parenthesis is at open, with its path and arguments. app.route() gives one
// call for each link of its chain, and what is not a route gives none.
func routeCalls(f *file, c jsCall, open int) []jsCall {
	args := split(inside(f.text, open))
	if len(args) == 0 {
		return nil
	}
	p, isPath := str(args[0])
	if isPath {
		args = args[1:]
	}
	var out []jsCall
	switch {
	case c.verb == "route" && isPath:
		calls, _ := chain(f.text, closing(f.text, open)+1)
		for _, x := range calls {
			out = append(out, jsCall{on: c.on, verb: x.name, path: p, args: split(x.args), off: x.off})
		}
	case c.verb == "use", isPath && (p == "" || p[0] == '/' || p == "*") && len(args) > 0:
		c.path, c.args = p, args
		out = append(out, c)
	}
	return out
}

func (p *jsProject) mount() {
	next := map[string][]mounted{}
	for _, f := range p.files {
		for _, c := range jsCalls(f) {
			if c.verb != "use" && c.verb != "register" {
				continue
			}
			var guards []string
			for _, a := range c.args {
				g := p.routerFile(f, a)
				if g == nil || g == f {
					guards = addAll(guards, guardNames(a))
					continue
				}
				for _, b := range p.base(f, c.on) {
					next[g.path] = append(next[g.path], mounted{b.prefix + "/" + c.path,
						addAll(slices.Clone(b.guards), guards)})
				}
			}
		}
	}
	p.mounts = next
}

// base are the prefixes of a router: the ones of its file, and the ones of another router of the same file.
func (p *jsProject) base(f *file, on string) []mounted {
	from := p.mounts[f.path]
	if len(from) == 0 {
		from = []mounted{{}}
	}
	var out []mounted
	for _, c := range jsCalls(f) {
		if c.verb != "use" || c.on == on || !slices.Contains(c.args, on) {
			continue
		}
		guards := guardNames(c.args[:len(c.args)-1]...)
		for _, b := range from {
			out = append(out, mounted{b.prefix + "/" + c.path, addAll(slices.Clone(b.guards), guards)})
		}
	}
	if len(out) == 0 {
		return from
	}
	return out
}

var requireCall = regexp.MustCompile(`^require\(\s*['"]([^'"]+)['"]\s*\)`)

// routerFile is the file of a router that is passed to use(); nil when the argument is not one.
func (p *jsProject) routerFile(f *file, arg string) *file {
	if m := requireCall.FindStringSubmatch(arg); m != nil {
		return p.t.jsModule(f, m[1])
	}
	name, _, _ := strings.Cut(strings.TrimSuffix(strings.SplitN(arg, "(", 2)[0], ".routes"), ".")
	g, _ := p.t.jsFrom(f, name)
	if g != nil && len(jsCalls(g)) == 0 {
		return nil
	}
	return g
}

var (
	reExport = regexp.MustCompile(`export\s*\{([^}]*)\}\s*from\s*['"]([^'"]+)['"]`)
	reAll    = regexp.MustCompile(`export\s*\*\s*from\s*['"]([^'"]+)['"]`)
)

// jsFrom finds the file where a name of f comes from, and its name there. It follows the index files that only pass
// on what others export.
func (t *tree) jsFrom(f *file, name string) (*file, string) {
	g, orig := t.jsImported(f, name)
	for range 4 {
		if g == nil || orig == "" || orig == "default" {
			break
		}
		next, as := t.passedOn(g, orig)
		if next == nil {
			break
		}
		g, orig = next, as
	}
	if orig == "default" {
		orig = ""
	}
	return g, orig
}

func (t *tree) passedOn(g *file, name string) (*file, string) {
	for _, m := range reExport.FindAllStringSubmatch(g.text, -1) {
		for _, x := range strings.Split(m[1], ",") {
			if w := strings.Fields(x); len(w) > 0 && w[len(w)-1] == name {
				return t.jsModule(g, m[2]), w[0]
			}
		}
	}
	for _, m := range reAll.FindAllStringSubmatch(g.text, -1) {
		x := t.jsModule(g, m[1])
		if x == nil {
			continue
		}
		if regexp.MustCompile(`export\s+(?:default\s+)?(?:async\s+)?(?:function|const|class|let|var)\s+` +
			regexp.QuoteMeta(name) + `\b`).MatchString(x.text) {
			return x, name
		}
		if y, as := t.passedOn(x, name); y != nil {
			return y, as
		}
	}
	if regexp.MustCompile(`export\s*\{[^}]*\b` + regexp.QuoteMeta(name) +
		`\b`).MatchString(g.text) { // import X from './X'; export { X }
		if x, orig := t.jsImported(g, name); x != nil {
			return x, cmpOr(orig, "default")
		}
	}
	return nil, ""
}

func (t *tree) jsImported(f *file, name string) (*file, string) {
	for _, m := range jsImport.FindAllStringSubmatch(f.text, -1) {
		if m[1] == name || m[3] == name {
			return t.jsModule(f, m[5]), ""
		}
		for _, x := range strings.Split(m[2]+m[4], ",") {
			w := strings.FieldsFunc(x, func(r rune) bool { return r == ' ' || r == ':' || r == '\n' || r == '\t' })
			if len(w) > 0 && w[len(w)-1] == name {
				return t.jsModule(f, m[5]), w[0]
			}
		}
	}
	return nil, ""
}

var jsExts = []string{"", ".js", ".ts", ".tsx", ".jsx", ".vue", ".mjs", ".cjs", ".svelte", "/index.js", "/index.ts",
	"/index.tsx", "/index.jsx"}

func (t *tree) jsModule(f *file, mod string) *file {
	if strings.HasPrefix(mod, ".") {
		base := path.Join(path.Dir(f.path), mod)
		for _, e := range jsExts {
			if g := t.files[base+e]; g != nil {
				return g
			}
			if g := t.files[strings.TrimSuffix(base, ".js")+e]; g != nil {
				return g
			}
		}
		return nil
	}
	if a, rest, ok := strings.Cut(mod, "/"); ok && (a == "@" || a == "~" || a == "src" || a == "app" || a == "$lib") {
		var names []string
		for _, e := range jsExts {
			names = append(names, rest+e)
		}
		return t.find(f.path, names...)
	}
	return nil
}

func guardNames(args ...string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "[") {
			out = append(out, guardNames(split(inside(a, 0))...)...)
			continue
		}
		name, in := call(a)
		if !jsWord.MatchString(name) || !jsGuard.MatchString(name) || jsNotGuard.MatchString(name) ||
			strings.HasPrefix(name, "function") {
			continue
		}
		if name == "session" || name == "passport.session" || name == "require" || strings.HasSuffix(name, "Session") {
			continue
		}
		name = name[strings.LastIndexByte(name, '.')+1:]
		if s := strs(strings.Join(in, ",")); len(s) > 0 {
			name += "(" + strings.Join(s, ",") + ")"
		}
		out = append(out, name)
	}
	return out
}

func (p *jsProject) routes(f *file) []Route {
	var out []Route
	var inFile []string
	for _, c := range jsCalls(f) {
		if c.verb == "use" {
			if c.path == "" {
				inFile = addAll(inFile, guardNames(c.args...))
			}
			continue
		}
		method := map[string]string{"get": "GET", "post": "POST", "put": "PUT", "patch": "PATCH", "delete": "DELETE",
			"del": "DELETE", "all": "GET"}[c.verb]
		if method == "" || strings.Contains(c.path, "*") || len(c.args) == 0 {
			continue
		}
		guards := guardNames(c.args[:len(c.args)-1]...)
		for _, b := range p.base(f, c.on) {
			r := Route{Method: method, Path: b.prefix + "/" + c.path, Ref: f.ref(c.off)}
			r.Guards = addAll(addAll(slices.Clone(b.guards), inFile), guards)
			// What runs before says what fields are checked, and not what is done.
			for _, a := range c.args[:len(c.args)-1] {
				var before Route
				before.Ref = r.Ref
				p.handler(&before, f, a)
				r.Fields = mergeFields(r.Fields, before.Fields)
			}
			p.handler(&r, f, c.args[len(c.args)-1])
			r.Page = r.Page || r.Method == "GET" && len(r.views) > 0
			out = append(out, r)
		}
	}
	return out
}

package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	flaskUse    = regexp.MustCompile(`(?m)^\s*(?:from|import)\s+(?:flask|fastapi|quart|sanic|bottle)\b`)
	pyRouteDeco = regexp.MustCompile(`^([\w.]+)\.(route|get|post|put|patch|delete)\(`)
	blueprint   = regexp.MustCompile(`(?m)^[ \t]*(\w+)[ \t]*=[ \t]*(?:\w+\.)*(?:Blueprint|APIRouter)\(`)
	registerBP  = regexp.MustCompile(`\.(?:register_blueprint|include_router)\(`)
	urlRule     = regexp.MustCompile(`(\w+)\.add_url_rule\(`)
	guardWord   = regexp.MustCompile(
		`(?i)login|permission|admin|role|auth|confirm|staff|superuser|fresh|requires?|passes_test|guard|` +
			`verified`)
	pyRender   = regexp.MustCompile(`(?:render_template|TemplateResponse|\brender)\(`)
	pyRedirect = regexp.MustCompile(`redirect\(|redirect_back\(|HttpResponseRedirect\(`)
	pyFormUse  = regexp.MustCompile(`\b(?:\w+\.)*([A-Z]\w*Form\w*)\(|\bform_class\s*=\s*(?:\w+\.)*(\w+)`)
	urlFor     = regexp.MustCompile(`(?:url_for|reverse|reverse_lazy|redirect)\(\s*['"]([\w.:\-]+)['"]`)
	statusCode = regexp.MustCompile(
		`(?:abort|status|sendStatus|status_code\s*=|HttpStatus\.|http\.Status)\W{0,2}([45]\d\d)\b`)
)

// group is a set of routes with a prefix: a blueprint or a router.
type group struct {
	name, prefix string
	guards       []string
}

func readFlask(t *tree) ([]Route, bool) {
	used := slices.ContainsFunc(t.with(".py"), func(f *file) bool { return flaskUse.MatchString(f.text) })
	if !used {
		return nil, false
	}
	groups := t.blueprints()
	var out []Route
	for _, f := range t.with(".py") {
		for _, d := range pyDefs(f) {
			for _, deco := range d.decorators {
				out = append(out, t.flaskRoutes(d, deco, groups)...)
			}
		}
		out = append(out, t.urlRules(f, groups)...)
	}
	return out, true
}

// blueprints returns the groups by "file#variable".
func (t *tree) blueprints() map[string]*group {
	groups := map[string]*group{}
	for _, f := range t.with(".py") {
		for _, m := range blueprint.FindAllStringSubmatchIndex(f.text, -1) {
			kw, rest := named(split(inside(f.text, m[1]-1)))
			g := &group{}
			if len(rest) > 0 {
				g.name, _ = str(rest[0])
			}
			g.prefix, _ = str(cmpOr(kw["url_prefix"], kw["prefix"]))
			groups[f.path+"#"+f.text[m[2]:m[3]]] = g
		}
	}
	for _, f := range t.with(".py") {
		for _, m := range registerBP.FindAllStringIndex(f.text, -1) {
			kw, rest := named(split(inside(f.text, m[1]-1)))
			p, ok := str(cmpOr(kw["url_prefix"], kw["prefix"]))
			if !ok || len(rest) == 0 {
				continue
			}
			if g := t.groupOf(f, rest[0], groups); g != nil {
				if kw["prefix"] != "" { // FastAPI adds the two prefixes; Flask uses the last one.
					p += g.prefix
				}
				g.prefix = p
			}
		}
		t.groupGuards(f, groups)
	}
	return groups
}

// groupGuards reads the checks that run before every route of a blueprint.
func (t *tree) groupGuards(f *file, groups map[string]*group) {
	for _, d := range pyDefs(f) {
		i := slices.IndexFunc(d.decorators, func(s string) bool { return strings.HasSuffix(s, ".before_request") })
		if i < 0 {
			continue
		}
		if g := t.groupOf(f, strings.TrimSuffix(d.decorators[i], ".before_request"), groups); g != nil {
			g.guards = addAll(g.guards, pyGuards(d.decorators))
		}
	}
}

// groupOf follows the imports until the file that creates the blueprint.
func (t *tree) groupOf(f *file, name string, groups map[string]*group) *group {
	name = strings.TrimSpace(name)
	for range 5 {
		if g := groups[f.path+"#"+name]; g != nil {
			return g
		}
		head, tail, dotted := strings.Cut(name, ".")
		next, orig := t.pyImport(f, head)
		if next == nil {
			return nil
		}
		if dotted {
			orig = tail
		} else if orig == "" {
			orig = head
		}
		f, name = next, orig
	}
	return nil
}

func (t *tree) flaskRoutes(d *pyDef, deco string, groups map[string]*group) []Route {
	m := pyRouteDeco.FindStringSubmatch(deco)
	if m == nil {
		return nil
	}
	_, args := call(deco)
	kw, rest := named(args)
	p, ok := "", false
	if len(rest) > 0 {
		p, ok = str(rest[0])
	} else {
		p, ok = str(cmpOr(kw["rule"], kw["path"]))
	}
	if !ok {
		return nil
	}
	methods := []string{strings.ToUpper(m[2])}
	if m[2] == "route" {
		if methods = strs(kw["methods"]); len(methods) == 0 {
			methods = []string{"GET"}
		}
	}
	return t.pyRoutes(d, t.groupOf(d.file, m[1], groups), p, methods)
}

func (t *tree) pyRoutes(d *pyDef, g *group, p string, methods []string) []Route {
	name := d.name
	guards := pyGuards(d.decorators)
	if g != nil {
		p = strings.TrimSuffix(g.prefix, "/") + "/" + strings.TrimPrefix(p, "/")
		guards = addAll(slices.Clone(g.guards), guards)
		if g.name != "" {
			name = g.name + "." + name
		}
	}
	var out []Route
	for _, method := range methods {
		r := Route{Method: strings.ToUpper(method), Path: p, Name: name, Handler: d.name, Ref: d.file.ref(d.off),
			Guards: guards}
		t.pyBody(&r, d.file, d.body)
		if g != nil && g.name != "" {
			for i, x := range r.Then {
				if strings.HasPrefix(x, ".") {
					r.Then[i] = g.name + x
				}
			}
		}
		out = append(out, r)
	}
	return out
}

func pyGuards(decorators []string) []string {
	var out []string
	for _, d := range decorators {
		name, args := call(d)
		if pyRouteDeco.MatchString(d) || !guardWord.MatchString(name) || strings.Contains(name, "limit") {
			continue
		}
		name = name[strings.LastIndexByte(name, '.')+1:]
		if len(args) > 0 {
			name += "(" + strings.Join(cleanArgs(args), ",") + ")"
		}
		out = append(out, name)
	}
	return out
}

func cleanArgs(args []string) []string {
	var out []string
	for _, a := range args {
		if v, ok := str(a); ok {
			a = v
		}
		if !strings.HasPrefix(a, "raise_exception") && !strings.HasPrefix(a, "lambda") {
			out = append(out, a)
		}
	}
	return out
}

// pyBody reads what a view does: its templates, its forms, its codes and where it goes.
func (t *tree) pyBody(r *Route, f *file, body string) {
	r.body = body
	for _, m := range pyRender.FindAllStringIndex(body, -1) {
		for _, s := range strs(inside(body, m[1]-1)) {
			if ext := path.Ext(s); ext == ".html" || ext == ".j2" || ext == ".jinja2" || ext == ".txt" {
				r.views = addAll(r.views, []string{s})
			}
		}
	}
	for _, m := range pyFormUse.FindAllStringSubmatch(body, -1) {
		r.Fields = mergeFields(r.Fields, t.formOf(f, m[1]+m[2]))
	}
	for _, m := range urlFor.FindAllStringSubmatch(body, -1) {
		r.Then = addAll(r.Then, []string{m[1]})
	}
	r.Codes = codesOf(body)
	r.redirects = pyRedirect.MatchString(body)
	r.Page = r.Method == "GET" && len(r.views) > 0
}

func codesOf(body string) []int {
	var out []int
	for _, m := range statusCode.FindAllStringSubmatch(body, -1) {
		n := int(m[1][0]-'0')*100 + int(m[1][1]-'0')*10 + int(m[1][2]-'0')
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// urlRules reads bp.add_url_rule('/x', view_func=View.as_view('x'), methods=[...]).
func (t *tree) urlRules(f *file, groups map[string]*group) []Route {
	var out []Route
	for _, m := range urlRule.FindAllStringSubmatchIndex(f.text, -1) {
		kw, rest := named(split(inside(f.text, m[1]-1)))
		if len(rest) == 0 {
			continue
		}
		p, ok := str(rest[0])
		view := kw["view_func"]
		if view == "" && len(rest) > 2 {
			view = rest[2]
		}
		name, _, isClass := strings.Cut(view, ".as_view(")
		g := t.groupOf(f, f.text[m[2]:m[3]], groups)
		if !ok || view == "" {
			continue
		}
		if isClass {
			out = append(out, t.classRules(f, g, p, name)...)
		} else {
			out = append(out, t.functionRule(f, g, p, name, strs(kw["methods"]))...)
		}
	}
	return out
}

// functionRule is the rule of a function, which answers to GET when no method is given.
func (t *tree) functionRule(f *file, g *group, p, name string, methods []string) []Route {
	d := t.def(f, "def", name)
	if d == nil {
		return nil
	}
	if len(methods) == 0 {
		methods = []string{"GET"}
	}
	return t.pyRoutes(d, g, p, methods)
}

// classRules are the rules of a class view, one for each method of HTTP that it has.
func (t *tree) classRules(f *file, g *group, p, name string) []Route {
	c := t.def(f, "class", name)
	if c == nil {
		return nil
	}
	var out []Route
	for method, d := range t.methods(c) {
		if method == "get" || method == "post" || method == "put" || method == "patch" || method == "delete" {
			out = append(out, t.pyRoutes(d, g, p, []string{method})...)
		}
	}
	return out
}

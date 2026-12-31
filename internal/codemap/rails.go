package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	rubyLine    = regexp.MustCompile(`(?m)^[ \t]*(\w+)[ \t(]*([^\n]*)$`)
	rubySymbol  = regexp.MustCompile(`:(\w+)`)
	rubyTo      = regexp.MustCompile(`(?:to:\s*|=>\s*)['"]([\w/]+)#(\w+)['"]`)
	rubyAs      = regexp.MustCompile(`\bas:\s*:?['"]?(\w+)`)
	rubyOnly    = regexp.MustCompile(`only:\s*(\[[^\]]*\]|:\w+|%i\[[^\]]*\])`)
	rubyExcept  = regexp.MustCompile(`except:\s*(\[[^\]]*\]|:\w+|%i\[[^\]]*\])`)
	rubyDef     = regexp.MustCompile(`(?m)^([ \t]*)def[ \t]+(?:self\.)?(\w+[?!]?)`)
	rubyBefore  = regexp.MustCompile(`(?m)^[ \t]*(skip_)?before_action[ \t]+((?:[^\n]*,[ \t]*\n)*[^\n]*)`)
	rubyPermit  = regexp.MustCompile(`(?:require\(:(\w+)\)\s*\.)?permit\(`)
	rubyRender  = regexp.MustCompile(`\brender[ (]+(?:template:\s*|action:\s*)?[:'"](\w[\w/]*)`)
	rubyRedir   = regexp.MustCompile(`redirect_to[ (]+@?([\w]+)`)
	rubyValid   = regexp.MustCompile(`(?m)^[ \t]*validates[ \t]+((?::\w+,?[ \t]*)+)((?:[^\n]*,[ \t]*\n)*[^\n]*)`)
	rubyPresent = regexp.MustCompile(`(?m)^[ \t]*validates_(presence|uniqueness)_of[ \t]+([^\n]*)`)
	rubyConst   = regexp.MustCompile(`(?m)^[ \t]*([A-Z_]+)\s*=\s*(/.*/\w*)`)
)

type railsScope struct{ path, module, as, resource, kind string }

type railsReader struct {
	t   *tree
	f   *file
	out []Route
}

func readRails(t *tree) ([]Route, bool) {
	f := t.find("", "config/routes.rb")
	if f == nil {
		return nil, false
	}
	r := &railsReader{t: t, f: f}
	stack := []railsScope{{}}
	for _, m := range rubyLine.FindAllStringSubmatchIndex(f.text, -1) {
		word, rest := f.text[m[2]:m[3]], strings.TrimSuffix(strings.TrimSpace(f.text[m[4]:m[5]]), ")")
		opens := strings.HasSuffix(rest, "do") || regexp.MustCompile(`do\s*\|\w+\|$`).MatchString(rest)
		if word == "end" && len(stack) > 1 {
			stack = stack[:len(stack)-1]
			continue
		}
		next := r.line(word, rest, stack[len(stack)-1], f.ref(m[2]))
		if opens {
			stack = append(stack, next)
		}
	}
	for i := range r.out {
		r.action(&r.out[i])
	}
	return r.out, true
}

// line reads one line of the routes and returns the scope of its block.
func (r *railsReader) line(word, rest string, s railsScope, ref string) railsScope {
	name := ""
	if v := strs(rest); len(v) > 0 && strings.IndexAny(rest[:1], `'"`) == 0 {
		name = v[0]
	} else if m := rubySymbol.FindStringSubmatch(rest); m != nil && strings.HasPrefix(rest, ":") {
		name = m[1]
	}
	switch word {
	case "namespace":
		s.path, s.module, s.as = join(s.path, name), s.module+name+"/", s.as+name+"_"
	case "scope":
		if m := regexp.MustCompile(`module:\s*[:'"]+(\w+)`).FindStringSubmatch(rest); m != nil {
			s.module += m[1] + "/"
		}
		s.path = join(s.path, name)
	case "resources", "resource":
		return r.resources(word, rest, s, ref)
	case "member":
		s.kind = "member"
	case "collection":
		s.kind = "collection"
	case "root":
		if m := regexp.MustCompile(`['"]([\w/]+)#(\w+)['"]`).FindStringSubmatch(rest); m != nil {
			r.out = append(r.out, Route{Method: "GET", Path: join(s.path, "/"), Name: s.as + "root",
				Handler: s.module + m[1] + "#" + m[2], Ref: ref})
		}
	case "get", "post", "put", "patch", "delete":
		r.verb(word, rest, name, s, ref)
	case "devise_for":
		r.devise(name, ref)
	}
	return s
}

func (r *railsReader) verb(word, rest, name string, s railsScope, ref string) {
	names := []string{name}
	if strings.HasPrefix(rest, ":") { // get :following, :followers
		names = nil
		for _, m := range rubySymbol.FindAllStringSubmatch(strings.SplitN(rest, "to:", 2)[0], -1) {
			names = append(names, m[1])
		}
	}
	for _, n := range names {
		p, h := join(s.path, n), s.module+strings.Trim(n, "/")
		if i := strings.LastIndexByte(h, '/'); i > 0 {
			h = h[:i] + "#" + h[i+1:]
		}
		as := strings.ReplaceAll(strings.Trim(n, "/"), "/", "_")
		if s.resource != "" {
			h, as = s.module+s.resource+"#"+n, n+"_"+s.as+singular(s.resource)
			if s.kind == "collection" {
				p, as = join(strings.TrimSuffix(s.path, "/{"+singular(s.resource)+"_id}"), n), n+"_"+s.as+s.resource
			} else {
				p = strings.Replace(p, "{"+singular(s.resource)+"_id}", "{id}", 1)
			}
		}
		if m := rubyTo.FindStringSubmatch(rest); m != nil {
			h = s.module + m[1] + "#" + m[2]
		}
		if m := rubyAs.FindStringSubmatch(rest); m != nil {
			as = s.as + m[1]
		}
		r.out = append(r.out, Route{Method: strings.ToUpper(word), Path: p, Name: as, Handler: h, Ref: ref})
	}
}

func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies"):
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "sses"), strings.HasSuffix(s, "xes"), strings.HasSuffix(s, "ches"), strings.HasSuffix(s,
		"shes"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "ss"):
		return s
	}
	return strings.TrimSuffix(s, "s")
}

func symbols(s string) []string {
	var out []string
	if in, ok := strings.CutPrefix(s, "%i["); ok {
		return strings.Fields(strings.TrimSuffix(in, "]"))
	}
	for _, m := range rubySymbol.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

func (r *railsReader) resources(word, rest string, s railsScope, ref string) railsScope {
	head, _, _ := strings.Cut(rest, " do")
	var last railsScope
	names := head
	if i := regexp.MustCompile(`,\s*\w+:`).FindStringIndex(head); i != nil {
		names = head[:i[0]]
	}
	only, except := rubyOnly.FindStringSubmatch(head), rubyExcept.FindStringSubmatch(head)
	for _, n := range symbols(names) {
		base, one := join(s.path, n), singular(n)
		ctrl := n
		if word == "resource" {
			ctrl, one = n+"s", n
		}
		for _, a := range resourceActions {
			act := map[string]string{"create": "new", "store": "create"}[a[0]]
			act = cmpOr(act, a[0])
			tail := strings.Replace(a[2], "/create", "/new", 1)
			if filtered(only, except, act) {
				continue
			}
			if word == "resource" {
				if act == "index" {
					continue
				}
				tail = strings.Replace(tail, "/{id}", "", 1)
			}
			as := map[string]string{"index": s.as + n, "create": s.as + n, "new": "new_" + s.as + one,
				"edit": "edit_" + s.as + one}[act]
			r.out = append(r.out, Route{Method: strings.Replace(a[1], "PUT", "PATCH", 1), Path: base + tail,
				Name:    cmpOr(as, s.as+one),
				Handler: s.module + ctrl + "#" + act, Ref: ref})
		}
		last = railsScope{path: base, module: s.module, as: s.as, resource: ctrl, kind: ""}
		if word == "resources" {
			last.path = base + "/{" + one + "_id}"
		}
	}
	return last
}

// filtered tells whether the options only: and except: of Rails leave an action out.
func filtered(only, except []string, act string) bool {
	return (only != nil && !slices.Contains(symbols(only[1]), act)) || (except != nil &&
		slices.Contains(symbols(except[1]), act))
}

func (r *railsReader) devise(name, ref string) {
	pw := []Field{{Name: singular(name) + "[email]", Type: "email", Ref: "devise", Rules: []Rule{{Type: "email",
		Ref: "devise"}}},
		{Name: singular(name) + "[password]", Type: "password", Ref: "devise"}}
	for _, x := range [][2]string{{"/sign_in", "session"}, {"/sign_up", "registration"}, {"/password/new",
		"password"}} {
		fs := pw
		if x[1] == "password" {
			fs = pw[:1]
		}
		r.out = append(r.out, Route{Method: "GET", Path: "/" + name + x[0], Page: true, Fields: fs, Ref: ref,
			Name: "new_" + singular(name) + "_" + x[1], views: []string{"devise/" + x[1] + "s/new"}})
	}
}

// action reads the method of the controller that answers a route.
func (r *railsReader) action(x *Route) {
	ctrl, act, ok := strings.Cut(x.Handler, "#")
	if !ok {
		return
	}
	f := r.t.find(r.f.path, "app/controllers/"+ctrl+"_controller.rb")
	view := []string{ctrl + "/" + act}
	if f == nil {
		return
	}
	body, off := rubyMethod(f, act)
	if off > 0 {
		x.Ref = f.ref(off)
	}
	x.body = body
	x.Guards = addAll(x.Guards, r.guards(f, act, 0))
	if m := rubyRender.FindStringSubmatch(body); m != nil && x.Method == "GET" {
		view = []string{m[1]}
		if !strings.Contains(m[1], "/") {
			view[0] = ctrl + "/" + m[1]
		}
	}
	if x.Method == "GET" && r.t.viewFileOf("app/views/", view[0]) != nil {
		x.Page, x.views = true, view
	}
	for _, m := range rubyRedir.FindAllStringSubmatch(body, -1) {
		x.Then = addAll(x.Then, []string{m[1]})
	}
	x.redirects = len(x.Then) > 0
	x.Codes = codesOf(body)
	if x.Method != "GET" {
		x.Fields = r.permitted(f, body)
	}
}

func rubyMethod(f *file, name string) (string, int) {
	for _, m := range rubyDef.FindAllStringSubmatchIndex(f.text, -1) {
		if f.text[m[4]:m[5]] != name {
			continue
		}
		if line, _, _ := strings.Cut(f.text[m[1]:], "\n"); strings.HasSuffix(strings.TrimSpace(line), "; end") {
			return "", m[4]
		}
		end := strings.Index(f.text[m[1]:], "\n"+f.text[m[2]:m[3]]+"end")
		if end < 0 {
			end = len(f.text) - m[1]
		}
		return f.text[m[1] : m[1]+end], m[4]
	}
	return "", 0
}

func (r *railsReader) guards(f *file, act string, depth int) []string {
	out := r.inheritedGuards(f, act, depth)
	for _, m := range rubyAllow.FindAllStringSubmatch(f.text, -1) {
		if only := rubyOnly.FindStringSubmatch(m[1]); only == nil || slices.Contains(symbols(only[1]), act) {
			out = slices.DeleteFunc(out, func(g string) bool { return strings.Contains(g, "authenticat") })
		}
	}
	return ownGuards(f, act, out)
}

// inheritedGuards are the ones of the parent controller and of the concerns that a controller includes.
func (r *railsReader) inheritedGuards(f *file, act string, depth int) []string {
	var out []string
	if m := regexp.MustCompile(`class\s+\S+\s*<\s*([\w:]+)Controller`).FindStringSubmatch(f.text); m != nil &&
		depth < 4 {
		base := strings.ToLower(regexp.MustCompile(`([a-z])([A-Z])`).ReplaceAllString(strings.ReplaceAll(m[1], "::",
			"/"), "${1}_$2"))
		if g := r.t.find(f.path, "controllers/"+base+"_controller.rb"); g != nil && g != f {
			out = r.guards(g, act, depth+1)
		}
	}
	for _, m := range rubyInclude.FindAllStringSubmatch(f.text, -1) { // A concern can bring its own before_action.
		for _, n := range strings.Split(m[1], ",") {
			if g := r.t.find(f.path, "concerns/"+snake(strings.TrimSpace(n))+".rb"); g != nil && depth < 4 {
				out = addAll(out, r.guards(g, act, depth+1))
			}
		}
	}
	return out
}

// ownGuards applies the before_action and skip_before_action of a controller to what it inherits.
func ownGuards(f *file, act string, out []string) []string {
	for _, m := range rubyBefore.FindAllStringSubmatch(f.text, -1) {
		only, except := rubyOnly.FindStringSubmatch(m[2]), rubyExcept.FindStringSubmatch(m[2])
		if filtered(only, except, act) {
			continue
		}
		for _, n := range symbols(regexp.MustCompile(`,\s*(only|except|if|unless):`).Split(m[2], 2)[0]) {
			if m[1] != "" {
				out = slices.DeleteFunc(out, func(g string) bool { return g == n })
			} else if guardWord.MatchString(n) || strings.Contains(n, "logged") || strings.Contains(n, "correct") ||
				strings.Contains(n, "signed") {
				out = addAll(out, []string{n})
			}
		}
	}
	return out
}

// permitted reads params.require(:user).permit(:name) and adds the validations of the model.
func (r *railsReader) permitted(f *file, body string) []Field {
	s := body
	if m := regexp.MustCompile(`\b(\w+_params)\b`).FindStringSubmatch(body); m != nil {
		s, _ = rubyMethod(f, m[1])
	}
	m := rubyPermit.FindStringSubmatchIndex(s)
	if m == nil {
		return nil
	}
	model := ""
	if m[2] >= 0 {
		model = s[m[2]:m[3]]
	}
	var out []Field
	for _, n := range symbols(inside(s, m[1]-1)) {
		fd := Field{Name: n, Ref: f.path}
		if model != "" {
			fd.Name = model + "[" + n + "]"
		}
		out = append(out, fd)
	}
	return enrich(out, r.t.railsModel(model))
}

// railsModel reads the validations of a model.
func (t *tree) railsModel(name string) []Field {
	f := t.find("", "app/models/"+name+".rb")
	if name == "" || f == nil {
		return nil
	}
	consts := map[string]string{}
	for _, m := range rubyConst.FindAllStringSubmatch(f.text, -1) {
		consts[m[1]] = strings.Trim(strings.TrimRight(m[2], "imx"), "/")
	}
	var out []Field
	add := func(field, ref string, rules []Rule) {
		out = mergeFields(out, []Field{{Name: name + "[" + field + "]", Type: "model:", Ref: ref, Rules: rules}})
	}
	for _, m := range rubyValid.FindAllStringSubmatchIndex(f.text, -1) {
		ref := f.ref(m[2])
		for _, n := range symbols(f.text[m[2]:m[3]]) {
			add(n, ref, rubyRules(f.text[m[4]:m[5]], consts, ref))
		}
	}
	for _, m := range rubyPresent.FindAllStringSubmatchIndex(f.text, -1) {
		kind := map[string]string{"presence": "required", "uniqueness": "unique"}[f.text[m[2]:m[3]]]
		for _, n := range symbols(f.text[m[4]:m[5]]) {
			add(n, f.ref(m[2]), []Rule{{Type: kind, Ref: f.ref(m[2])}})
		}
	}
	if i := strings.Index(f.text, "has_secure_password"); i >= 0 {
		ref := f.ref(i)
		add("password", ref, []Rule{{Type: "required", Ref: ref}, {Type: "maxLength", Value: "72", Ref: ref}})
		add("password_confirmation", ref, []Rule{{Type: "equalTo", Value: name + "[password]", Ref: ref}})
	}
	return out
}

func rubyRules(s string, consts map[string]string, ref string) []Rule {
	kw, _ := named(split(s))
	msg := func(v string) string {
		m := regexp.MustCompile(`message:\s*["']([^"']+)`).FindStringSubmatch(v)
		if m == nil {
			return ""
		}
		return m[1]
	}
	var out []Rule
	if v := kw["presence"]; v != "" && v != "false" {
		out = append(out, Rule{Type: "required", Message: msg(v), Ref: ref})
	}
	if v := kw["uniqueness"]; v != "" && v != "false" {
		out = append(out, Rule{Type: "unique", Message: msg(v), Ref: ref})
	}
	if v := kw["length"]; v != "" {
		in, _ := named(split(inside(v, 0)))
		for _, x := range [][2]string{{"minimum", "minLength"}, {"maximum", "maxLength"}} {
			if in[x[0]] != "" {
				out = append(out, Rule{Type: x[1], Value: in[x[0]], Message: msg(v), Ref: ref})
			}
		}
	}
	if v := kw["format"]; v != "" {
		in, _ := named(split(inside(v, 0)))
		re := strings.Trim(in["with"], "/")
		if c := consts[in["with"]]; c != "" {
			re = c
		}
		out = append(out, Rule{Type: "pattern", Value: re, Message: msg(v), Ref: ref})
		if strings.Contains(in["with"], "EMAIL") {
			out = append(out, Rule{Type: "email", Message: msg(v), Ref: ref})
		}
	}
	return out
}

var (
	rubyInclude = regexp.MustCompile(`(?m)^[ \t]*include[ \t]+([A-Z][\w:, ]*)`)
	rubyAllow   = regexp.MustCompile(
		`(?m)^[ \t]*(?:allow_unauthenticated_access|require_unauthenticated_access)\b([^\n]*)`)
	camel = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

func snake(s string) string {
	return strings.ToLower(camel.ReplaceAllString(strings.ReplaceAll(s, "::", "/"), "${1}_$2"))
}

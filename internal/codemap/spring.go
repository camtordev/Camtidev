package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	springClass = regexp.MustCompile(`@(?:Rest)?Controller\b`)
	javaClass   = regexp.MustCompile(`(?m)^\s*(?:public\s+|open\s+|final\s+|abstract\s+)*class\s+(\w+)`)
	mapping     = regexp.MustCompile(`@(Get|Post|Put|Patch|Delete|Request)Mapping\b`)
	javaConst   = regexp.MustCompile(`static\s+final\s+String\s+(\w+)\s*=\s*([^;]+);`)
	javaMethod  = regexp.MustCompile(`(\w+)\s*\(`)
	javaReturn  = regexp.MustCompile(`(?:return|ModelAndView|setViewName)\b\s*\(?([^;]*);`)
	javaGuard   = regexp.MustCompile(`@(PreAuthorize|Secured|RolesAllowed)\(([^\n]*)\)`)
	matcher     = regexp.MustCompile(`\.(?:antMatchers|requestMatchers|mvcMatchers)\(`)
	javaField   = regexp.MustCompile(`(?m)^\s*(?:private|protected|public|` +
		`@field:\S*)?\s*(?:va[lr]\s+)?(?:final\s+)?([\w<>\[\], .]+?)\s+(\w+)\s*(?:=[^;\n]*)?;`)
	annotation = regexp.MustCompile(`@(?:field:)?(\w+)`)
	javaParam  = regexp.MustCompile(`@(?:Valid|Validated|ModelAttribute|RequestBody)\b`)
	reqParam   = regexp.MustCompile(`@RequestParam\b(\([^)]*\))?\s*(?:final\s+)?[\w<>\[\]]+\s+(\w+)`)
)

type javaProject struct {
	t      *tree
	consts map[string]string // consts are by "Class.NAME" and by "NAME".
	open   []string          // open are the patterns that anyone can enter.
	closed bool              // closed tells that every other route asks for a login.
	roles  map[string]string // roles are the rules of a pattern.
}

func readSpring(t *tree) ([]Route, bool) {
	files := t.with(".java", ".kt")
	if !slices.ContainsFunc(files, func(f *file) bool { return springClass.MatchString(f.text) }) {
		return nil, false
	}
	p := &javaProject{t: t, consts: map[string]string{}, roles: map[string]string{}}
	for _, f := range files {
		class := ""
		if m := javaClass.FindStringSubmatch(f.text); m != nil {
			class = m[1]
		}
		for _, m := range javaConst.FindAllStringSubmatch(f.text, -1) {
			if v, ok := str(m[2]); ok {
				p.consts[class+"."+m[1]] = v
				p.consts[m[1]] = v
			}
		}
	}
	var out []Route
	for _, f := range files {
		p.security(f)
	}
	for _, f := range files {
		if springClass.MatchString(f.text) {
			out = append(out, p.controller(f)...)
		}
	}
	for _, f := range files {
		out = append(out, p.viewControllers(f)...)
	}
	for i := range out {
		out[i].Guards = addAll(out[i].Guards, p.guardOf(cleanPath(out[i].Path)))
	}
	return out, true
}

var viewController = regexp.MustCompile(`addViewController\(`)

// viewControllers reads registry.addViewController("/login").setViewName("login").
func (p *javaProject) viewControllers(f *file) []Route {
	var out []Route
	for _, m := range viewController.FindAllStringIndex(f.text, -1) {
		x, ok := p.value(inside(f.text, m[1]-1))
		calls, _ := chain(f.text, closing(f.text, m[1]-1)+1)
		if !ok || len(calls) == 0 || calls[0].name != "setViewName" {
			continue
		}
		v, _ := p.value(calls[0].args)
		out = append(out, Route{Method: "GET", Path: x, Page: true, Ref: f.ref(m[0]), views: []string{v}})
	}
	return out
}

// value resolves a string, a constant or a sum of both.
func (p *javaProject) value(s string) (string, bool) {
	out := ""
	for _, x := range splitAt(s, '+') {
		if v, ok := str(x); ok {
			out += v
			continue
		}
		v, ok := p.consts[x]
		if !ok {
			if v, ok = p.consts[x[strings.LastIndexByte(x, '.')+1:]]; !ok {
				return "", false
			}
		}
		out += v
	}
	return out, s != ""
}

func (p *javaProject) paths(args string) []string {
	kw, rest := named(split(args))
	list := cmpOr(kw["value"], kw["path"])
	if list == "" && len(rest) > 0 {
		list = strings.Join(rest, ",")
	}
	if list == "" {
		return []string{""}
	}
	if strings.HasPrefix(list, "{") || strings.HasPrefix(list, "[") {
		list = inside(list, 0)
	}
	var out []string
	for _, x := range split(list) {
		if v, ok := p.value(x); ok {
			out = append(out, v)
		}
	}
	return out
}

// security reads the rules of HttpSecurity.
func (p *javaProject) security(f *file) {
	for _, m := range matcher.FindAllStringIndex(f.text, -1) {
		end := closing(f.text, m[1]-1)
		if end < 0 {
			continue
		}
		calls, _ := chain(f.text, end+1)
		if len(calls) == 0 {
			continue
		}
		for _, x := range p.paths(inside(f.text, m[1]-1)) {
			if calls[0].name == "permitAll" {
				p.open = append(p.open, x)
			} else {
				p.roles[x] = calls[0].name + "(" + strings.Join(strs(calls[0].args), ",") + ")"
			}
		}
	}
	p.closed = p.closed || regexp.MustCompile(`anyRequest\(\)\s*\.\s*authenticated`).MatchString(f.text)
}

func (p *javaProject) guardOf(route string) []string {
	for _, k := range slices.Sorted(keys(p.roles)) {
		if antMatch(k, route) {
			return []string{p.roles[k]}
		}
	}
	if p.closed && !slices.ContainsFunc(p.open, func(x string) bool { return antMatch(x, route) }) {
		return []string{"authenticated"}
	}
	return nil
}

func keys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func antMatch(pattern, route string) bool {
	if base, ok := strings.CutSuffix(pattern, "/**"); ok {
		return route == base || strings.HasPrefix(route, base+"/")
	}
	q := strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, `[^/]*`)
	return regexp.MustCompile("^" + q + "$").MatchString(route)
}

func (p *javaProject) controller(f *file) []Route {
	c := javaClass.FindStringIndex(f.text)
	if c == nil {
		return nil
	}
	rest := strings.Contains(f.text[:c[0]], "@RestController")
	prefixes, head := []string{""}, f.text[:c[0]]
	if m := regexp.MustCompile(`@RequestMapping\s*\(`).FindStringIndex(head); m != nil {
		prefixes = p.paths(inside(f.text, m[1]-1))
	}
	guards := p.guards(head)
	var out []Route
	for _, m := range mapping.FindAllStringSubmatchIndex(f.text[c[1]:], -1) {
		at := c[1] + m[1]
		args := ""
		if at < len(f.text) && f.text[at] == '(' {
			args = inside(f.text, at)
			at = closing(f.text, at) + 1
		}
		verb := strings.ToUpper(f.text[c[1]+m[2] : c[1]+m[3]])
		if verb == "REQUEST" {
			verb = "GET"
			if x := regexp.MustCompile(`RequestMethod\.(\w+)`).FindStringSubmatch(args); x != nil {
				verb = x[1]
			}
		}
		for _, pre := range prefixes {
			for _, x := range p.paths(args) {
				r := Route{Method: verb, Path: join(pre, x), Guards: slices.Clone(guards)}
				p.method(&r, f, c[1]+m[0], at, rest)
				out = append(out, r)
			}
		}
	}
	return out
}

func (p *javaProject) guards(s string) []string {
	var out []string
	for _, m := range javaGuard.FindAllStringSubmatch(s, -1) {
		out = append(out, strings.Trim(m[2], `"{}`))
	}
	return out
}

func (p *javaProject) method(r *Route, f *file, from, at int, rest bool) {
	name, open := methodName(f, at)
	if open < 0 {
		return
	}
	r.Handler = name
	r.Ref = f.ref(open)
	// The other annotations of a method can be before or after its mapping.
	start := max(strings.LastIndexByte(f.text[:from], '}'), strings.LastIndexByte(f.text[:from], ';')) + 1
	r.Guards = addAll(r.Guards, p.guards(f.text[start:open]))
	params, end := inside(f.text, open), closing(f.text, open)
	brace := strings.IndexByte(f.text[end:], '{')
	if brace < 0 {
		return
	}
	r.body = inside(f.text, end+brace)
	for _, x := range split(params) {
		r.Fields = mergeFields(r.Fields, p.param(f, x))
	}
	if rest || strings.Contains(f.text[start:open], "@ResponseBody") {
		return
	}
	p.returns(r, f)
}

// methodName finds the first method after at, skipping annotations: its name and where its parameters open, or -1.
func methodName(f *file, at int) (string, int) {
	for i := at; ; {
		m := javaMethod.FindStringSubmatchIndex(f.text[i:])
		if m == nil {
			return "", -1
		}
		if strings.HasSuffix(f.text[:i+m[2]], "@") || strings.HasSuffix(f.text[:i+m[2]], ".") { // Another annotation.
			end := closing(f.text, i+m[1]-1)
			if end < 0 {
				return "", -1
			}
			i = end + 1
			continue
		}
		return f.text[i+m[2] : i+m[3]], i + m[1] - 1
	}
}

// returns reads what a method of a controller answers with: a redirect or a view.
func (p *javaProject) returns(r *Route, f *file) {
	for _, m := range javaReturn.FindAllStringSubmatch(r.body, -1) {
		for _, a := range append([]string{m[1]}, split(insideFirst(m[1]))...) {
			v, ok := p.value(strings.Trim(a, "() "))
			if to, found := strings.CutPrefix(v, "redirect:"); found {
				r.Then = addAll(r.Then, []string{to})
			} else if ok && v != "" && !strings.ContainsAny(v, " ") && !strings.HasPrefix(v, "/") &&
				p.t.viewFileOf(f.path, v) != nil {
				r.views = addAll(r.views, []string{v})
			}
		}
	}
	if len(r.views) == 0 {
		r.views = p.helperViews(f, r.body)
	}
	r.Codes = codesOf(r.body)
	r.redirects = len(r.Then) > 0
	r.Page = r.Method == "GET" && len(r.views) > 0
}

func insideFirst(s string) string { return inside(s, strings.IndexByte(s, '(')) }

// param reads the class of a @Valid parameter; without annotation, a class of the project that ends in Request or Form.
func (p *javaProject) param(f *file, s string) []Field {
	if m := reqParam.FindStringSubmatch(s); m != nil {
		name := m[2]
		if v := strs(m[1]); len(v) > 0 {
			name = v[0]
		}
		return []Field{{Name: name, Ref: f.path}}
	}
	w := strings.Fields(regexp.MustCompile(`@\w+(\([^)]*\))?`).ReplaceAllString(s, " "))
	if len(w) < 2 {
		return nil
	}
	class := w[len(w)-2]
	if !javaParam.MatchString(s) && !regexp.MustCompile(`(Request|Form|Dto|DTO)$`).MatchString(class) {
		return nil
	}
	g := p.t.find(f.path, class+".java", class+".kt")
	if g == nil {
		return nil
	}
	return p.bean(g)
}

// bean reads the fields of a class with the rules of Bean Validation.
func (p *javaProject) bean(f *file) []Field {
	c := javaClass.FindStringIndex(f.text)
	if c == nil {
		return nil
	}
	body, at := f.text[c[1]:], 0
	var out []Field
	if m := javaParent.FindStringSubmatch(f.text); m != nil {
		if g := p.t.find(f.path, m[1]+".java", m[1]+".kt"); g != nil && g != f {
			out = p.bean(g)
		}
	}
	for _, m := range javaField.FindAllStringSubmatchIndex(body, -1) {
		kind := strings.TrimSpace(body[m[2]:m[3]])
		if strings.Contains(body[m[0]:m[1]], "static") || strings.HasPrefix(kind, "return") || strings.HasPrefix(kind,
			"import") {
			continue
		}
		notes := body[at:max(at, m[4])]
		at = m[1]
		fd := Field{Name: body[m[4]:m[5]], Ref: f.ref(c[1] + m[4])}
		fd.Rules = p.beanRules(notes, fd.Ref)
		out = append(out, fd)
	}
	return out
}

func (p *javaProject) beanRules(notes, ref string) []Rule {
	var out []Rule
	for _, m := range annotation.FindAllStringSubmatchIndex(notes, -1) {
		args := ""
		if m[1] < len(notes) && notes[m[1]] == '(' {
			args = inside(notes, m[1])
		}
		kw, rest := named(split(args))
		msg, _ := p.value(kw["message"])
		add := func(kind, value string) {
			out = append(out, Rule{Type: kind, Value: value, Message: msg, Ref: ref})
		}
		value := kw["value"]
		if value == "" && len(rest) > 0 {
			value = rest[0]
		}
		switch notes[m[2]:m[3]] {
		case "NotBlank", "NotNull", "NotEmpty":
			add("required", "")
		case "Email":
			add("email", "")
		case "Size", "Length":
			if kw["min"] != "" {
				add("minLength", kw["min"])
				if kw["min"] != "0" { // An empty input arrives as "", which is shorter.
					add("required", "")
				}
			}
			if kw["max"] != "" {
				add("maxLength", kw["max"])
			}
		case "Min", "DecimalMin":
			add("min", strings.Trim(value, `"L`))
		case "Max", "DecimalMax":
			add("max", strings.Trim(value, `"L`))
		case "Pattern":
			v, _ := p.value(kw["regexp"])
			add("pattern", v)
		}
	}
	return out
}

var javaHelper = regexp.MustCompile(`return\s+(\w+)\(`)

// helperViews reads the views of a method of the same class whose result is returned, such as addPagination(model).
func (p *javaProject) helperViews(f *file, body string) []string {
	var out []string
	for _, m := range javaHelper.FindAllStringSubmatch(body, -1) {
		d := regexp.MustCompile(`(?m)^\s+(?:private|public|protected)[\w<>, ]*\s` + m[1] + `\(`).FindStringIndex(f.text)
		if d == nil {
			continue
		}
		end := closing(f.text, d[1]-1)
		open := strings.IndexByte(f.text[max(0, end):], '{')
		if end < 0 || open < 0 {
			continue
		}
		for _, x := range javaReturn.FindAllStringSubmatch(inside(f.text, end+open), -1) {
			if v, ok := p.value(strings.Trim(x[1], "() ")); ok && v != "" && p.t.viewFileOf(f.path, v) != nil {
				out = addAll(out, []string{v})
			}
		}
	}
	return out
}

var javaParent = regexp.MustCompile(`class\s+\w+\s+extends\s+(\w+)`)

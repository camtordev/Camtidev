package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	nextPage   = regexp.MustCompile(`^(?:.*/)?(?:src/)?app/(?:(.*)/)?page\.(?:tsx|jsx|js|ts)$`)
	nextAPI    = regexp.MustCompile(`^(?:.*/)?(?:src/)?app/(?:(.*)/)?route\.(?:ts|js)$`)
	pagesFile  = regexp.MustCompile(`^(?:.*/)?(?:src/)?pages/(.*)\.(tsx|jsx|js|ts|vue|astro)$`)
	sveltePage = regexp.MustCompile(`^(?:.*/)?src/routes/(?:(.*)/)?\+page\.svelte$`)
	routeGroup = regexp.MustCompile(`(^|/)(?:\([^)]*\)|@[^/]*)`)
	nextVerb   = regexp.MustCompile(`export\s+(?:async\s+function\s+|const\s+)(GET|POST|PUT|PATCH|DELETE)\b`)
	jsxRoute   = regexp.MustCompile(`<\w*Route\b`)
	objRoute   = regexp.MustCompile(`\{\s*(?:\w+:\s*[^,{}]+,\s*)*?path:\s*(['"\x60][^'"\x60]*['"\x60])`)
	lazyFile   = regexp.MustCompile(`import\(\s*(?:/\*.*?\*/\s*)?['"]([^'"]+)['"]\s*\)`)
	component  = regexp.MustCompile(`<\s*([A-Z]\w*)`)
	ngTemplate = regexp.MustCompile(`templateUrl:\s*['"]([^'"]+)['"]`)
	jsxChild   = regexp.MustCompile(`<([A-Z]\w*)\b`)
)

// readFileRoutes reads the frameworks where each file of a folder is a screen: Next, Nuxt, SvelteKit and Astro.
func readFileRoutes(t *tree) ([]Route, bool) {
	pages := t.usesPagesFolder()
	var out []Route
	for _, f := range t.with(".js", ".jsx", ".ts", ".tsx", ".vue", ".svelte", ".astro") {
		p, ok := "", false
		for _, re := range []*regexp.Regexp{nextPage, sveltePage} {
			if m := re.FindStringSubmatch(f.path); m != nil {
				p, ok = m[1], true
			}
		}
		if m := pagesFile.FindStringSubmatch(f.path); m != nil && pages {
			p, ok = strings.TrimSuffix(strings.TrimSuffix(m[1], "index"), "/"), !strings.HasPrefix(path.Base(m[1]), "_")
			if strings.HasPrefix(m[1], "api/") {
				out = append(out, Route{Method: "POST", Path: p, Ref: f.ref(0), body: f.text,
					Fields: guardClauses(f.text, f.ref(0))})
				continue
			}
		}
		if m := nextAPI.FindStringSubmatch(f.path); m != nil {
			for _, v := range nextVerb.FindAllStringSubmatchIndex(f.text, -1) {
				r := Route{Method: f.text[v[2]:v[3]], Path: routeGroup.ReplaceAllString(m[1], "$1"), Ref: f.ref(v[0]),
					body: f.text, Codes: codesOf(f.text)}
				r.Fields = mergeFields(guardClauses(f.text, r.Ref), t.schemas(f, f.text))
				out = append(out, r)
			}
			continue
		}
		if ok {
			r := Route{Method: "GET", Path: routeGroup.ReplaceAllString(p, "$1"), Page: true, Ref: f.ref(0)}
			t.component(&r, f, 0, map[string]bool{})
			out = append(out, r)
		}
	}
	t.gate = t.nextGuards(out)
	return out, len(out) > 0
}

// usesPagesFolder tells whether pages/ makes routes; in a plain React project it is only a folder.
func (t *tree) usesPagesFolder() bool {
	return slices.ContainsFunc(t.paths, func(p string) bool {
		b := path.Base(p)
		return strings.HasPrefix(b, "next.config") || strings.HasPrefix(b, "nuxt.config") || strings.HasPrefix(b,
			"astro.config") ||
			strings.HasSuffix(p, "pages/_app.js") || strings.HasSuffix(p, "pages/_app.tsx") || strings.HasSuffix(p,
			"pages/_app.jsx")
	})
}

// component reads the forms of a component and of the ones of the project that it shows.
func (t *tree) component(r *Route, f *file, depth int, seen map[string]bool) {
	if seen[f.path] || depth > 3 || len(seen) > 40 {
		return
	}
	seen[f.path] = true
	r.body += f.text
	src := f
	if m := ngTemplate.FindStringSubmatch(f.text); m != nil {
		if g := t.files[path.Join(path.Dir(f.path), m[1])]; g != nil {
			src = g
		}
	}
	r.Title = cmpOr(r.Title, titleOf(src.text))
	r.Forms = append(r.Forms, t.ownForms(src)...)
	r.Links = append(r.Links, links(src)...)
	checks := guardClauses(f.text, f.ref(0))
	for i := range checks { // A check of a component is about a field only when the screen shows it.
		checks[i].Type = "model:"
	}
	r.Fields = mergeFields(mergeFields(r.Fields, checks), t.schemas(f, f.text))
	for _, m := range jsxChild.FindAllStringSubmatch(src.text, -1) {
		if low := strings.ToLower(m[1]); strings.Contains(low, "layout") || strings.Contains(low, "nav") ||
			strings.Contains(low, "header") ||
			strings.Contains(low, "footer") || strings.Contains(low, "sidebar") {
			continue
		}
		if g, _ := t.jsFrom(f, m[1]); g != nil {
			t.component(r, g, depth+1, seen)
		}
	}
}

// readClientRouter reads React Router, Vue Router and the routes of Angular.
func readClientRouter(t *tree) ([]Route, bool) {
	var out []Route
	for _, f := range t.with(".js", ".jsx", ".ts", ".tsx") {
		if jsxRoute.MatchString(f.text) {
			out = append(out, t.jsxRoutes(f)...)
		}
		if strings.Contains(f.text, "createBrowserRouter") || strings.Contains(f.text, "createRouter") ||
			strings.Contains(f.text, "VueRouter") ||
			strings.Contains(f.text, "useRoutes") || strings.Contains(f.text, "@angular/router") ||
			strings.Contains(f.text, "RouteObject") {
			out = append(out, t.objectRoutes(f, 0, len(f.text), "", nil)...)
		}
	}
	return out, len(out) > 0
}

func (t *tree) jsxRoutes(f *file) []Route {
	var out []Route
	stack := []openRoute{{}}
	for _, m := range regexp.MustCompile(`</?\w*Routes?\b`).FindAllStringIndex(f.text, -1) {
		word := f.text[m[0]:m[1]]
		if strings.HasSuffix(word, "Routes") {
			continue
		}
		if strings.HasPrefix(word, "</") {
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		end := tagEnd(f.text, m[1])
		if end < 0 {
			continue
		}
		r, inner := t.jsxRoute(f, m, end, stack[len(stack)-1])
		if r != nil {
			out = append(out, *r)
		}
		if inner != nil {
			stack = append(stack, *inner)
		}
	}
	return out
}

// openRoute is a <Route> that is not closed yet: its children hang from its path and share its guards.
type openRoute struct {
	path   string
	guards []string
}

// jsxRoute reads the <Route> at m that ends at end: its screen, if it shows one, and what it leaves open, if it is not
// closed by itself.
func (t *tree) jsxRoute(f *file, m []int, end int, top openRoute) (*Route, *openRoute) {
	raw := f.text[m[1]:end]
	a := attributes(raw, raw)
	p, _ := str(strings.Trim(a["path"], "{}"))
	p = cmpOr(p, strings.Trim(a["path"], "{}"))
	if _, index := a["index"]; !strings.HasPrefix(p, "/") && (p != "" || index) {
		p = top.path + "/" + p
	}
	el := cmpOr(a["element"], cmpOr(a["component"], a["render"]))
	selfClosed := strings.HasSuffix(strings.TrimSpace(raw), "/")
	if el == "" && !selfClosed {
		el, _, _ = strings.Cut(f.text[end+1:], "</")
		if strings.Contains(el, "<Route") {
			el = ""
		}
	}
	guards := addAll(slices.Clone(top.guards), wrapperGuards(f.text[m[0]:m[1]][1:], el))
	var route *Route
	if p != "" && !strings.Contains(p, "*") && el != "" && !strings.Contains(el, "Navigate") &&
		!strings.Contains(el, "Redirect") {
		r := Route{Method: "GET", Path: p, Page: true, Guards: guards, Ref: f.ref(m[0])}
		t.elementOf(&r, f, el)
		route = &r
	}
	if selfClosed {
		return route, nil
	}
	return route, &openRoute{cmpOr(p, top.path), guards}
}

// wrapperGuards reads <PrivateRoute> and element={<RequireAuth><Page/></RequireAuth>}.
func wrapperGuards(tag, el string) []string {
	var out []string
	if tag != "Route" && jsGuard.MatchString(tag) {
		out = append(out, tag)
	}
	names := component.FindAllStringSubmatch(el, -1)
	for i, m := range names {
		if i+1 < len(names) && jsGuard.MatchString(m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

func (t *tree) elementOf(r *Route, f *file, el string) {
	names := component.FindAllStringSubmatch(el, -1)
	name := strings.Trim(el, "{} ()=>")
	if len(names) > 0 {
		name = names[len(names)-1][1]
	}
	if m := lazyFile.FindStringSubmatch(el); m != nil {
		if g := t.jsModule(f, m[1]); g != nil {
			t.component(r, g, 0, map[string]bool{})
		}
		return
	}
	r.Handler = name
	g, _ := t.jsFrom(f, name)
	if g == nil {
		if m := regexp.MustCompile(regexp.QuoteMeta(name) +
			`\s*=\s*(?:React\.)?lazy[^\n]*`).FindString(f.text); m != "" {
			if x := lazyFile.FindStringSubmatch(m); x != nil {
				g = t.jsModule(f, x[1])
			}
		}
	}
	if g != nil {
		t.component(r, g, 0, map[string]bool{})
	}
}

// objectRoutes reads { path: 'x', component: X, children: [...] }.
func (t *tree) objectRoutes(f *file, from, to int, prefix string, guards []string) []Route {
	var out []Route
	for at := from; at < to; {
		m := objRoute.FindStringSubmatchIndex(f.text[at:to])
		if m == nil {
			break
		}
		open := at + m[0]
		end := closing(f.text, open)
		if end < 0 {
			break
		}
		p, _ := str(f.text[at+m[2] : at+m[3]])
		if !strings.HasPrefix(p, "/") {
			p = prefix + "/" + p
		}
		kw, _ := named(split(f.text[open+1 : end]))
		mine := slices.Clone(guards)
		for _, k := range []string{"canActivate", "beforeEnter"} {
			mine = addAll(mine, split(strings.Trim(kw[k], "[]")))
		}
		if strings.Contains(kw["meta"], "equiresAuth: true") || strings.Contains(kw["meta"], "auth: true") {
			mine = addAll(mine, []string{"requiresAuth"})
		}
		el := cmpOr(kw["component"], cmpOr(kw["element"], kw["loadComponent"]))
		if el != "" && !strings.Contains(p, "*") && !strings.Contains(el, "Navigate") && !childAtRoot(kw["children"]) {
			r := Route{Method: "GET", Path: p, Page: true, Guards: addAll(slices.Clone(mine), wrapperGuards("Route",
				el)), Ref: f.ref(open)}
			t.elementOf(&r, f, el)
			out = append(out, r)
		}
		if i := strings.Index(f.text[open:end], "children:"); i >= 0 {
			out = append(out, t.objectRoutes(f, open+i, end, strings.TrimSuffix(p, "/"), mine)...)
		}
		at = end + 1
	}
	return out
}

func childAtRoot(s string) bool {
	return strings.Contains(s, "index: true") || strings.Contains(s, "path: ''") || strings.Contains(s, `path: ""`)
}

// Package codemap reads the source code of a web system, without running or building it, and returns what its users
// can see and do: routes, screens, forms, fields, rules, messages and permissions, each one with its file and line.
//
// It never guesses: what a reader does not understand is left out, and Map.Missing says what kind of thing is absent.
package codemap

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Rule is a check of a field. Value depends on Type: maxLength has a number and equalTo has another field.
type Rule struct {
	Type, Value, Message, Ref string
	AI                        bool // AI tells that an LLM proposed it and its line proves it.
}

// Field is an input of a form.
type Field struct {
	Name, Label, Type, Ref string
	Options                []string
	Rules                  []Rule
}

// Link is a link of a template to another screen.
type Link struct{ Name, To, Ref string }

// Form is a form of a template: where it sends and what it asks.
type Form struct {
	Action, Method, Submit, Ref string
	Fields                      []Field
}

// Route is an entry of the system: a screen when Page is true, and otherwise something that the server does.
type Route struct {
	Method, Path, Ref string
	Name              string // Name is the name that the code gives to the route.
	Handler           string
	Title             string
	Page              bool
	Guards            []string
	Fields            []Field
	Forms             []Form
	Codes             []int
	Then              []string // Then are the routes where it redirects.
	Effects           []string // Effects are what it changes, such as "create Customer" or "send mail".
	Links             []Link
	body              string
	views             []string
	opened            bool   // opened tells that its template was read.
	stack             string // stack is the name of the reader that found it.
	redirects         bool   // redirects tells that it answers only with a redirect.
}

// Map is what the code says about the system.
type Map struct {
	Stacks  []string
	Routes  []Route
	Missing []string
	text    string
	tree    *tree
}

// Has tells whether the code contains a text that the user reads, whatever its capitals and its spaces.
func (m *Map) Has(s string) bool {
	return len(s) > 1 && strings.Contains(m.text, plain(s))
}

func plain(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Body is the code of the function that answers a route.
func (r Route) Body() string { return r.body }

// Paths are the screens of the code.
func (m *Map) Paths() []string {
	var out []string
	for _, r := range m.Routes {
		if r.Page {
			out = append(out, r.Path)
		}
	}
	return out
}

// reader reads the routes of one family of frameworks; ok is false when the project does not use it.
type reader struct {
	name string
	read func(*tree) (routes []Route, ok bool)
}

func readers() []reader {
	return []reader{
		{"flask", readFlask}, {"django", readDjango}, {"laravel", readLaravel}, {"express", readExpress},
		{"nest", readNest}, {"spring", readSpring}, {"rails", readRails}, {"go", readGo},
		{"file routes", readFileRoutes}, {"client router", readClientRouter}, {"php", readPlainPHP},
	}
}

// Read reads the project of a folder.
func Read(root string) (*Map, error) {
	t, err := load(root)
	if err != nil {
		return nil, err
	}
	m := &Map{tree: t}
	var all strings.Builder
	for _, p := range t.paths {
		all.WriteString(plain(t.files[p].text) + "\n")
	}
	m.text = all.String()
	for _, r := range readers() {
		routes, ok := r.read(t)
		if !ok {
			continue
		}
		m.Stacks = append(m.Stacks, r.name)
		for i := range routes {
			routes[i].Path, routes[i].stack = cleanPath(routes[i].Path), r.name
		}
		m.Routes = append(m.Routes, routes...)
	}
	t.templates(m)
	d := t.database()
	for i := range m.Routes {
		m.Routes[i].Effects = effects(m.Routes[i].body)
		d.demand(&m.Routes[i])
	}
	link(t, m)
	for i := range m.Routes {
		r := &m.Routes[i]
		t.locate(r)
	}
	for i := range m.Routes {
		if r := &m.Routes[i]; len(r.Guards) == 0 && inlineGuard.MatchString(r.body[:min(len(r.body), 500)]) {
			r.Guards = []string{"login (inside the function)"}
		}
	}
	var twice []string
	m.Routes, twice = unique(m.Routes)
	m.Missing = append(missing(t, m), twice...)
	return m, nil
}

// inlineGuard is a function that starts by sending away whoever has no session.
var inlineGuard = regexp.MustCompile(
	`(?i)if\s+['"]\w+['"]\s+not\s+in\s+session|if\s*(?:\(\s*!|not)\s*\(?\s*(?:self\.)?(?:request\.user|` +
		`current_user|g\.user|req\.user|req\.session\.\w+|req\.isAuthenticated|auth\(\)->check|Auth::check|` +
		`session\.get\(|session)\b`)

// missing says what the readers could not learn, so that nobody takes an absence for a fact.
func missing(t *tree, m *Map) []string {
	var out []string
	if len(m.Stacks) == 0 {
		out = append(out, "no reader knows the framework of this code")
	}
	pages, blind := 0, 0
	for _, r := range m.Routes {
		if r.Page {
			pages++
			if len(r.views) == 0 && r.body == "" {
				blind++
			}
		}
	}
	for _, f := range t.with(".py") {
		if i := strings.Index(f.text, "def process_view"); i >= 0 && strings.Contains(f.text[i:], "is_authenticated") {
			out = append(out, "a middleware decides who can enter, and the code does not say it route by route: "+
				f.ref(i))
		}
	}
	if t.gate != "" {
		out = append(out, "a middleware decides who can enter, and the code does not say it route by route: "+t.gate)
	}
	if blind > 0 {
		out = append(out, plural(blind, "screen has", "screens have")+
			" no template or handler that the reader could open")
	}
	if len(m.Stacks) > 0 && pages == 0 {
		out = append(out, "the code has no screens: it is an API or its screens are in another project")
	}
	if t.skipped > 0 {
		out = append(out, plural(t.skipped, "file is", "files are")+" too big or minified, and it was not read")
	}
	return out
}

// unique joins the routes with the same method and path. When two systems of one repository answer the same path, such
// as an API and its client, it keeps the one that shows a screen and says it.
func unique(in []Route) ([]Route, []string) {
	var twice []string
	at := map[string]int{}
	var out []Route
	for _, r := range in {
		key := r.Method + " " + shape(r.Path)
		i, seen := at[key]
		if !seen {
			at[key] = len(out)
			out = append(out, r)
			continue
		}
		o := &out[i]
		if o.stack != r.stack {
			if o.Page && r.Page {
				twice = append(twice, "two parts of the code have a screen in "+r.Path+": "+o.Ref+" and "+r.Ref)
			}
			if (r.Page && !o.Page) || (r.Page && isClient(r.stack) && !isClient(o.stack)) {
				*o = r
			}
			continue
		}
		o.Page = o.Page || r.Page
		o.Guards = addAll(o.Guards, r.Guards)
		o.Fields = mergeFields(o.Fields, r.Fields)
		o.Forms = append(o.Forms, r.Forms...)
		o.Title = cmp.Or(o.Title, r.Title)
	}
	slices.SortFunc(out, func(a, b Route) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
	})
	return out, twice
}

func isClient(stack string) bool { return stack == "file routes" || stack == "client router" }

func addAll(to []string, xs []string) []string {
	for _, x := range xs {
		if x != "" && !slices.Contains(to, x) {
			to = append(to, x)
		}
	}
	return to
}

// mergeFields adds the fields of b to a; a field in both keeps the first data and gets the rules of the two.
func mergeFields(a, b []Field) []Field {
	for _, f := range b {
		i := slices.IndexFunc(a, func(x Field) bool { return sameName(x.Name, f.Name) })
		if i < 0 {
			a = append(a, f)
			continue
		}
		a[i].Label, a[i].Type = cmp.Or(a[i].Label, f.Label), cmp.Or(a[i].Type, f.Type)
		if len(a[i].Options) == 0 {
			a[i].Options = f.Options
		}
		a[i].Rules = mergeRules(slices.Clone(a[i].Rules), f.Rules)
	}
	return a
}

// sameName compares two names of a field; "user[email]" and "email" are the same one.
func sameName(a, b string) bool { return a == b || baseName(a) == baseName(b) }

func baseName(s string) string {
	s = strings.TrimSuffix(s, "[]")
	if i := strings.LastIndexByte(s, '['); i > 0 && strings.HasSuffix(s, "]") {
		return s[i+1 : len(s)-1]
	}
	return s
}

func mergeRules(a, b []Rule) []Rule {
	for _, r := range b {
		i := slices.IndexFunc(a, func(x Rule) bool { return x.Type == r.Type && x.Value == r.Value })
		if i < 0 {
			a = append(a, r)
		} else {
			a[i].Message = cmp.Or(a[i].Message, r.Message)
		}
	}
	return a
}

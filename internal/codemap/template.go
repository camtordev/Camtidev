package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// tag is one opening tag of a template, with its attributes as they are written.
type tag struct {
	name  string
	attrs map[string]string
	off   int // off is where the tag starts, and end is the offset after it.
	end   int
}

var (
	attribute = regexp.MustCompile(`([:@#*\w.\-\[\]()]+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s"'>{]+))?`)
	directive = regexp.MustCompile(`(?s)<%.*?%>|\{%.*?%\}|\{\{.*?\}\}|<\?(?:php|=).*?\?>`)
	include   = regexp.MustCompile(
		`(?:<%-?=?\s*(?:include|render)\(?\s*(?:partial:\s*)?|\{%-?\s*include\s+|@include\(\s*|` +
			`@component\(\s*|<@?#?include\s+)['"]([^'"]+)['"]|\{\{>\s*([\w./\-]+)|th:(?:replace|insert|` +
			`include)="~?\{?\s*([\w./\-]+)`)
	tagText = regexp.MustCompile(`(?s)<[^>]*>`)
	varying = regexp.MustCompile(`\{\{|\{%|<%|\$\{|<\?|\{[a-zA-Z(]|#\{|@\{`)
)

// masked hides the inside of the template directives, so that a quote or a > in them does not break a tag.
func masked(s string) string {
	return directive.ReplaceAllStringFunc(s, func(d string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return r
			}
			return '_'
		}, asciiOnly(d))
	})
}

// tags reads the opening tags of a template, of JSX too.
func tags(s string) []tag {
	m := masked(s)
	var out []tag
	for i := 0; i < len(m)-1; i++ {
		if m[i] != '<' || !isLetter(m[i+1]) {
			continue
		}
		j := i + 1
		for j < len(m) && (isLetter(m[j]) || (m[j] >= '0' && m[j] <= '9') || strings.IndexByte("-.:_", m[j]) >= 0) {
			j++
		}
		end := tagEnd(m, j)
		if end < 0 {
			continue
		}
		out = append(out, tag{name: m[i+1 : j], attrs: attributes(s[j:end], m[j:end]), off: i, end: end + 1})
		i = j - 1
	}
	return out
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func tagEnd(m string, j int) int {
	for ; j < len(m) && m[j] != '>'; j++ {
		switch m[j] {
		case '"', '\'':
			k := strings.IndexByte(m[j+1:], m[j])
			if k < 0 {
				return -1
			}
			j += k + 1
		case '{':
			k := closing(m, j)
			if k < 0 {
				return -1
			}
			j = k
		case '<':
			return -1
		}
	}
	if j >= len(m) {
		return -1
	}
	return j
}

func attributes(raw, m string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(m); {
		if m[i] == '{' { // {...register("name")} is not an attribute; fieldOf reads it.
			end := closing(m, i)
			if end < 0 {
				return out
			}
			i = end + 1
			continue
		}
		if strings.IndexByte(" \t\r\n/", m[i]) >= 0 {
			i++
			continue
		}
		x := attribute.FindStringSubmatchIndex(m[i:])
		if x == nil {
			break
		}
		name, at := strings.ToLower(m[i+x[2]:i+x[3]]), i+x[1]
		switch {
		case x[4] >= 0:
			out[name] = strings.Trim(raw[i+x[4]:i+x[5]], `"'`)
		case at+1 < len(m) && m[at] == '=' && m[at+1] == '{':
			end := closing(m, at+1)
			if end < 0 {
				return out
			}
			out[name] = "{" + raw[at+2:end] + "}"
			at = end + 1
		default:
			out[name] = "true"
		}
		i = at
	}
	return out
}

// text is what a user reads between two offsets; empty when it depends on the data.
func text(s string) string {
	s = strings.Join(strings.Fields(tagText.ReplaceAllString(s, " ")), " ")
	s = entities.Replace(s)
	if m := onlyTranslation.FindStringSubmatch(s); m != nil {
		s = m[1] + m[2]
	}
	if varying.MatchString(s) || len(s) > 90 {
		return ""
	}
	return s
}

var (
	entities        = strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&quot;", `"`, "&#39;", "'", "&times;", "×")
	onlyTranslation = regexp.MustCompile(
		`^(?:\{\{|\{%|\{!!)\s*(?:(?:__|_|trans|t)\s*\(?\s*['"]([^'"]+)['"]\s*\)?|(?:trans|` +
			`translate)\s+['"]([^'"]+)['"])\s*(?:\}\}|%\}|!!\})$`)
)

// view is a template once read, with the templates that it includes.
type view struct {
	title string
	forms []Form
	links []Link
}

// templates reads the template of every route.
func (t *tree) templates(m *Map) {
	seen := map[string]view{}
	for i := range m.Routes {
		r := &m.Routes[i]
		for _, name := range r.views {
			f := t.viewPath(r, name)
			if f == nil {
				continue
			}
			if f.ext == ".vue" || f.ext == ".tsx" || f.ext == ".jsx" || f.ext == ".svelte" {
				t.component(r, f, 0, map[string]bool{})
				continue
			}
			v, ok := seen[f.path]
			if !ok {
				v = view{title: titleOf(f.text), forms: t.forms(f, 0, map[string]bool{}), links: links(f)}
				seen[f.path] = v
			}
			r.opened = true
			r.Title = cmpOr(r.Title, v.title)
			r.Links = append(r.Links, v.links...)
			for _, x := range v.forms { // Two routes can share a template, and each one adds its own rules.
				x.Fields = slices.Clone(x.Fields)
				r.Forms = append(r.Forms, x)
			}
		}
	}
}

var viewExts = []string{"", ".html", ".ejs", ".pug", ".hbs", ".handlebars", ".blade.php", ".html.erb", ".ftlh",
	".ftl", ".vue",
	".jsx", ".tsx", ".svelte", ".twig", ".jsp", ".njk", ".html.haml", ".html.slim", ".js"}

func (t *tree) viewPath(r *Route, name string) *file {
	near, _, _ := strings.Cut(r.Ref, ":")
	return t.viewFileOf(near, name)
}

func (t *tree) viewFileOf(near, name string) *file {
	name = strings.TrimPrefix(path.Clean(name), "/")
	var names []string
	for _, e := range viewExts {
		names = append(names, name+e)
	}
	return t.find(near, names...)
}

// partial finds an included template; Rails writes it with an underscore.
func (t *tree) partial(f *file, name string) *file {
	if f.ext == ".erb" {
		name = path.Join(path.Dir(name), "_"+path.Base(name))
		if !strings.Contains(name, "/") {
			name = path.Join(path.Base(path.Dir(f.path)), name)
		}
	}
	if strings.HasPrefix(name, ".") || f.ext == ".ejs" {
		for _, e := range viewExts {
			if g := t.files[path.Join(path.Dir(f.path), name)+e]; g != nil {
				return g
			}
		}
	}
	if strings.HasSuffix(f.path, ".blade.php") {
		name = strings.ReplaceAll(name, ".", "/")
	}
	return t.viewFileOf(f.path, name)
}

var (
	blockTitle = regexp.MustCompile(`(?s)\{%-?\s*block\s+(?:head_)?title\s*-?%\}(.*?)\{%-?\s*endblock|` +
		`@section\(\s*'title'\s*,\s*'([^']+)'|provide\(?\s*:title,\s*["']([^"']+)|` +
		`<title[^>]*>(.*?)</title>`)
	heading = regexp.MustCompile(`(?s)<h([1-3])\b[^>]*>(.*?)</h[1-3]>`)
	hyphen  = regexp.MustCompile(`\s+[-|–·]\s+.*$|\{\{\s*super\(\)\s*\}\}.*$|\{\{.*$`)
)

// titleOf returns the fixed title of a screen: its first heading, or its page title.
func titleOf(s string) string {
	for _, m := range heading.FindAllStringSubmatch(s, -1) {
		if x := text(m[2]); x != "" {
			return x
		}
	}
	for _, m := range blockTitle.FindAllStringSubmatch(s, -1) {
		if x := text(hyphen.ReplaceAllString(strings.TrimSpace(m[1]+m[2]+m[3]+m[4]), "")); x != "" {
			return x
		}
	}
	return ""
}

var (
	parent = regexp.MustCompile(`(?m)^\s*(?:\{%-?\s*)?extends\s+['"]?([\w./\-]+)`)
	layout = regexp.MustCompile(`(?i)layout|base|default|main|master|mobile|app$`)
)

// parentForms reads the template that this one extends, when it is a screen and not the frame of every screen.
func (t *tree) parentForms(f *file, depth int, seen map[string]bool) []Form {
	m := parent.FindStringSubmatch(f.text)
	if m == nil || layout.MatchString(m[1]) {
		return nil
	}
	if g := t.viewFileOf(path.Join(path.Dir(f.path), "x"), m[1]); g != nil && g != f {
		return t.forms(g, depth+1, seen)
	}
	return nil
}

var fragmentName = regexp.MustCompile(`^[\w./\-]*\s*::\s*#?([\w\-]+)`)

// fragment reads only the named part of a Thymeleaf file, such as "parts/forms :: search".
func (t *tree) fragment(g *file, head, after string, all func() []Form) []Form {
	if !strings.Contains(head, "th:") {
		return all()
	}
	m := fragmentName.FindStringSubmatch(after)
	if m == nil {
		return all()
	}
	for _, x := range tags(g.text) {
		if name, _, _ := strings.Cut(x.attrs["th:fragment"], "("); strings.TrimSpace(name) != m[1] &&
			x.attrs["id"] != m[1] {
			continue
		}
		end := closeTag(g.text, x)
		body := g.text[x.off:end]
		rest := strings.TrimLeft(after[len(m[0]):], " ")
		var given map[string]string
		if strings.HasPrefix(rest, "(") { // A fragment with parameters, such as input(name='email').
			body, given = fillFragment(body, x.attrs["th:fragment"], split(inside(rest, 0)))
		}
		part := &file{path: g.path, ext: g.ext, text: spaces(g.text[:x.off]) + body}
		out := t.ownForms(part)
		for i := range out { // The fragment draws one input or another by its parameter "type".
			for j := range out[i].Fields {
				out[i].Fields[j].Type = cmpOr(given["type"], out[i].Fields[j].Type)
			}
		}
		return out
	}
	return nil
}

// closeTag returns the offset where the element of a tag ends.
func closeTag(s string, x tag) int {
	depth := 1
	for _, m := range regexp.MustCompile(`</?`+regexp.QuoteMeta(x.name)+`\b`).FindAllStringIndex(s[x.end:], -1) {
		if s[x.end+m[0]+1] == '/' {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			return x.end + m[0]
		}
	}
	return len(s)
}

// forms reads the forms of a template and of the ones that it includes.
func (t *tree) forms(f *file, depth int, seen map[string]bool) []Form {
	if depth > 3 || seen[f.path] {
		return nil
	}
	seen[f.path] = true
	if f.ext == ".pug" {
		if out := t.pugForms(f, 0); len(out) > 0 {
			return out
		}
		return t.parentForms(f, depth, seen)
	}
	out := append(t.ownForms(f), t.livewire(f, depth, seen)...)
	for _, m := range include.FindAllStringSubmatchIndex(f.text, -1) {
		out = t.withInclude(out, f, m, depth, seen)
	}
	return slices.DeleteFunc(out, func(x Form) bool {
		return depth == 0 && len(x.Fields) == 0 && x.Action == "" &&
			x.Method == ""
	})
}

// withInclude adds the forms of the template included at m. An include inside a form gives its fields to that form.
func (t *tree) withInclude(out []Form, f *file, m []int, depth int, seen map[string]bool) []Form {
	name := ""
	for g := 2; g < len(m); g += 2 {
		if m[g] >= 0 {
			name = f.text[m[g]:m[g+1]]
		}
	}
	g := t.partial(f, name)
	if g == nil || g == f {
		return out
	}
	in := t.fragment(g, f.text[m[0]:m[1]], f.text[m[1]:], func() []Form { return t.forms(g, depth+1, seen) })
	if i := slices.IndexFunc(out, func(x Form) bool { return x.from() < m[0] && m[0] < x.to() }); i >= 0 {
		for _, x := range in {
			out[i].Fields = mergeFields(out[i].Fields, x.Fields)
		}
		return out
	}
	return append(out, in...)
}

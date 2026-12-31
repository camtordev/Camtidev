package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	jsSend     = regexp.MustCompile(`\.(?:send|html|end)\(`)
	jsFailure  = regexp.MustCompile(`status\(\s*[45]\d\d\s*\)$`)
	jsTag      = regexp.MustCompile(`<[a-z][a-z0-9-]*(?:\s+[\w$]|\s*/?>)`)
	jsMarkup   = regexp.MustCompile(`<(?:h1|h2|form|body|main|table|section|div)\b`)
	jsJoin     = regexp.MustCompile("['\"`]\\s*\\+\\s*['\"`]")
	jsDestruct = regexp.MustCompile(`\{([^{}]+)\}\s*=\s*(\w+)\b`)
	jsEscape   = regexp.MustCompile(`\$\{\s*\w+\(\s*([\w.]+)\s*\)\s*\}`)
	localCall  = regexp.MustCompile(`(?:^|[^.\w$])([a-zA-Z_]\w*)\(`)
)

// jsHTML reads the HTML that a handler writes from JavaScript, as in res.send(views.form({ title: 'New' })).
func (p *jsProject) jsHTML(r *Route, f *file, body string) {
	for _, m := range jsSend.FindAllStringIndex(body, -1) {
		if jsFailure.MatchString(body[max(0, m[0]-20):m[0]]) {
			continue // The screen of an error is not the one of the route.
		}
		arg := strings.TrimSpace(inside(body, m[1]-1))
		name, args := call(arg)
		g, html := f, arg
		if jsWord.MatchString(name) && args != nil {
			if g, html = p.t.jsFunc(f, name); html == "" {
				continue
			}
			html = expand(g, fillParams(html, args), []string{name[strings.LastIndexByte(name, '.')+1:]})
		}
		if !jsMarkup.MatchString(html) {
			continue
		}
		html = jsEscape.ReplaceAllString(jsJoin.ReplaceAllString(html, ""), "${$1}")
		at := max(0, strings.Index(g.text, "function "+name[strings.LastIndexByte(name, '.')+1:]))
		part := &file{path: g.path, ext: ".html", text: strings.Repeat("\n", strings.Count(g.text[:at], "\n")) + html}
		r.Title = cmpOr(r.Title, titleOf(html))
		r.Links = append(r.Links, links(part)...)
		for _, x := range p.t.ownForms(part) {
			x.Ref, _, _ = strings.Cut(x.Ref, "@")
			r.Forms = append(r.Forms, x)
		}
		if r.Method == "GET" {
			r.Page, r.opened = true, true
		}
	}
}

// fillParams writes the fixed texts of a call inside the function: field('name', 'Name') gives ${name} and ${label}.
func fillParams(fn string, args []string) string {
	params := split(inside(fn, strings.IndexByte(fn, '(')))
	for i := range min(len(params), len(args)) {
		if v, ok := str(args[i]); ok {
			fn = put(fn, params[i], v)
			continue
		}
		if strings.HasPrefix(args[i], "{") {
			fn = fillObject(fn, params[i], args[i])
		}
	}
	return fn
}

// fillObject writes the fixed texts of an object argument, read in the function as param.key or destructured.
func fillObject(fn, param, arg string) string {
	given, _ := named(split(inside(arg, 0)))
	var names []string
	if in := strings.Trim(param, "{} "); in != param {
		names = split(in)
	}
	for _, m := range jsDestruct.FindAllStringSubmatch(fn, -1) {
		if m[2] == param {
			names = append(names, split(m[1])...)
		}
	}
	for k, x := range given {
		if v, ok := str(x); ok && slices.Contains(names, k) {
			fn = put(fn, k, v)
		}
		if v, ok := str(x); ok {
			fn = put(fn, param+"."+k, v)
		}
	}
	return fn
}

func put(fn, name, value string) string {
	re := regexp.MustCompile(`\$\{\s*(?:\w+\(\s*)?` + regexp.QuoteMeta(name) + `\s*\)?\s*\}`)
	return re.ReplaceAllLiteralString(fn, value)
}

// expand writes the functions of the file that a function calls in the place of the call. within are the functions that
// it is already inside of: one is never written inside itself.
func expand(f *file, fn string, within []string) string {
	if len(within) > 4 || len(fn) > 1<<18 {
		return fn
	}
	open := strings.IndexByte(fn, '{')
	if open < 0 {
		return fn
	}
	var out strings.Builder
	at := open
	out.WriteString(fn[:open])
	for {
		m := localCall.FindStringSubmatchIndex(fn[at:])
		if m == nil {
			break
		}
		name, end := fn[at+m[2]:at+m[3]], closing(fn, at+m[1]-1)
		inner := ""
		if end > 0 && name != "layout" && !slices.Contains(within, name) &&
			strings.Contains(f.text, "function "+name+"(") {
			inner = jsFuncIn(f, name)
		}
		if !jsTag.MatchString(inner) { // esc() has a "<" to replace it, and draws nothing
			out.WriteString(fn[at : at+m[1]])
			at += m[1]
			continue
		}
		out.WriteString(fn[at:at+m[2]] + "``+`" + markupOf(expand(f, fillParams(inner, split(inside(fn, at+m[1]-1))),
			append(slices.Clip(within), name))) + "`+``")
		at = end + 1
	}
	out.WriteString(fn[at:])
	return out.String()
}

// markupOf is what a function returns, without the code around it.
func markupOf(fn string) string {
	i := strings.LastIndex(fn, "return")
	if i < 0 {
		return ""
	}
	s := jsJoin.ReplaceAllString(strings.TrimSpace(fn[i+len("return"):]), "")
	return strings.Trim(strings.TrimRight(s, "}; \n"), "`'\"")
}

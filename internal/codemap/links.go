package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var rubyLink = regexp.MustCompile(`link_to\(?\s*["']([^"']+)["']\s*,\s*([\w.]+)`)

// links reads the links of a template. Their targets are still as they are written; the linker resolves them.
func links(f *file) []Link {
	var out []Link
	for _, x := range tags(f.text) {
		to := cmpOr(x.attrs["href"], cmpOr(x.attrs["to"], cmpOr(x.attrs["th:href"], cmpOr(x.attrs["routerlink"],
			x.attrs[":href"]))))
		if to == "" || (x.name != "a" && !strings.HasSuffix(x.name, "ink")) {
			continue
		}
		end := strings.Index(f.text[x.end:], "</"+x.name)
		if end < 0 {
			continue
		}
		name := text(f.text[x.end : x.end+end])
		if name = cmpOr(name, text(x.attrs["title"])); name != "" {
			out = append(out, Link{Name: name, To: to, Ref: f.ref(x.off)})
		}
	}
	for _, m := range rubyLink.FindAllStringSubmatchIndex(f.text, -1) {
		out = append(out, Link{Name: f.text[m[2]:m[3]], To: f.text[m[4]:m[5]], Ref: f.ref(m[0])})
	}
	return out
}

// links keeps the links that lead to a screen of the code.
func (l *linker) links(r *Route) {
	var out []Link
	for _, x := range r.Links {
		if strings.HasPrefix(x.To, "http") || strings.HasPrefix(x.To, "#") || strings.HasPrefix(x.To, "mailto:") {
			continue
		}
		f := Form{Action: x.To}
		k, ok := l.byKey["GET "+shape(l.action(r, &f))]
		if !ok || !l.routes[k].Page {
			continue
		}
		x.To = l.routes[k].Path
		if !slices.ContainsFunc(out, func(o Link) bool { return o.Name == x.Name && o.To == x.To }) {
			out = append(out, x)
		}
	}
	r.Links = out
}

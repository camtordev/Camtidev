package live

import (
	"context"
	_ "embed"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

//go:embed look.js
var lookJS string

// seenElement is a link, a button or a tab as the script of the page finds it.
type seenElement struct {
	Index                  int
	Name, Href, Role, Send string
	Row, Submit, Confirms  bool
	Box                    []int
	Fills                  []string
}

type seen struct {
	HTML                            bool // HTML is false for a file, such as a script or an image.
	Asks                            bool // Asks tells that the page wants a password.
	Path, Origin, Lang, Title, Text string
	Dialog                          bool
	Elements                        []seenElement
	Shows                           []string // Shows are its headings and the names of its columns.
	Fields                          []struct {
		Name, Label, Type, Pattern string
		Named, Required            bool
		MinLength, MaxLength       int
		Options                    []string
		Box                        []int
	}
}

func (x *tab) look(ctx context.Context) (seen, error) {
	var s seen
	err := x.eval(ctx, lookJS, &s)
	return s, err
}

// risky are the names of what could change something with a simple visit or click.
var risky = regexp.MustCompile(`(?i)log[-_ ]?out|sign[-_ ]?out|delete|elimin|borrar|remove|cerrar sesi|destroy|salir|` +
	`cancel(ar)?[-_ ]?(order|pedido|sub)|unsubscribe|deactivat|desactiv|vaciar|clear|pay\b|pagar`)

var dataSegment = regexp.MustCompile(`^(\d+|[0-9a-fA-F]{8,}|[0-9a-fA-F]{8}-[0-9a-fA-F-]{27})$`)

// router gives to each visited path the route that it belongs to.
type router struct{ routes []string }

func (r router) of(p string) string {
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return "/"
	}
	parts, best := strings.Split(p, "/"), ""
	for _, x := range r.routes {
		if fits(strings.Split(x, "/"), parts) && (best == "" || strings.Count(x, "{") < strings.Count(best, "{")) {
			best = x
		}
	}
	if best != "" {
		return best
	}
	for i, x := range parts {
		if dataSegment.MatchString(x) {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}

func fits(route, parts []string) bool {
	if len(route) != len(parts) {
		return false
	}
	for i := range route {
		if route[i] != parts[i] && !strings.Contains(route[i], "{") {
			return false
		}
	}
	return true
}

// inside returns the path of a link when it stays in the system.
func inside(origin, href string) (string, bool) {
	u, err := url.Parse(href)
	if err != nil || u.Scheme+"://"+u.Host != origin {
		return "", false
	}
	if strings.HasPrefix(u.Fragment, "/") { // A client application with its routes after the #.
		return "/#" + strings.SplitN(u.Fragment, "?", 2)[0], true
	}
	return u.Path, true
}

// elements turns what was seen into the elements of a screen. The names that are data of a record are left out.
func (v *visitor) elements(s seen, state, capture string) []Element {
	byTarget := map[string][]string{}
	target := make([]string, len(s.Elements))
	for i, e := range s.Elements {
		if p, ok := inside(s.Origin, e.Href); ok && e.Href != "" {
			target[i] = v.router.of(p)
			if !slices.Contains(byTarget[target[i]], e.Name) {
				byTarget[target[i]] = append(byTarget[target[i]], e.Name)
			}
		}
	}
	var out []Element
	for i, e := range s.Elements {
		x := Element{Role: e.Role, Name: e.Name, GoesTo: target[i], Confirms: e.Confirms, Fills: e.Fills,
			State: state, Capture: capture, Box: e.Box, Roles: []string{v.role}}
		if e.Send != "" {
			m, p, _ := strings.Cut(e.Send, " ")
			x.Submits = m + " " + v.router.of(p)
		}
		data := strings.Contains(target[i], "{") || e.Row
		if data && (len(byTarget[target[i]]) > 1 || !v.fixed(e.Name)) {
			x.Name = "(each record)"
		}
		if v.changes(x.Name) || repeated(out, x) {
			continue
		}
		out = append(out, x)
	}
	return out
}

// repeated reports whether an element says nothing new: it has no name, or there is one that is the same.
func repeated(list []Element, x Element) bool {
	return x.Name == "" || slices.ContainsFunc(list, func(o Element) bool {
		return o.Role == x.Role && o.Name == x.Name && o.GoesTo == x.GoesTo
	})
}

func fieldsOf(s seen, state, capture string) []Field {
	var out []Field
	for _, f := range s.Fields {
		if i := slices.IndexFunc(out, func(o Field) bool { return o.Name == f.Name }); i >= 0 {
			if f.Type == "radio" || f.Type == "checkbox" {
				out[i].Options = append(out[i].Options, f.Label)
			}
			continue
		}
		x := Field{Name: f.Name, Named: f.Named, Label: f.Label, Type: f.Type, State: state, Required: f.Required,
			MinLength: f.MinLength, MaxLength: f.MaxLength,
			Pattern: f.Pattern, Options: f.Options, Capture: capture, Box: f.Box}
		if f.Type == "radio" {
			x.Options, x.Label = []string{f.Label}, ""
		}
		out = append(out, x)
	}
	return out
}

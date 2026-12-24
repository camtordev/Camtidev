package springcode

import (
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// answer is what a matcher says of a route.
type answer int

const (
	no answer = iota
	yes
	unsure
)

// matcher chooses requests by method and path, as antMatchers and requestMatchers do.
type matcher struct {
	any    bool
	method string
	// paths are Ant patterns; none means every path.
	paths []string
	// opaque is true when some part of it is not in the code as a pattern.
	opaque bool
}

func (m matcher) match(method, uri string) answer {
	if m.any && !m.opaque {
		return yes
	}
	if m.method != "" && !strings.EqualFold(m.method, method) {
		return no
	}
	if len(m.paths) == 0 && !m.opaque && m.method != "" ||
		slices.ContainsFunc(m.paths, func(p string) bool { return antMatch(segments(p), segments(uri)) }) {
		return yes
	}
	if m.opaque {
		return unsure
	}
	return no
}

// matcherFuncs make a matcher from a pattern and, maybe, a method: AntPathRequestMatcher.antMatcher("/x"),
// mvc.pattern("/x"), new AntPathRequestMatcher("/x", "POST").
var matcherFuncs = []string{"antMatcher", "pattern", "matcher", "AntPathRequestMatcher", "PathPatternRequestMatcher",
	"MvcRequestMatcher"}

// matcherOf joins the arguments of a matcher method, which are alternatives, except for the HTTP method.
func (p *project) matcherOf(e expr, nodes []*ts.Node) matcher {
	var m matcher
	for _, n := range nodes {
		e.node = unparen(n)
		if method, ok := httpMethod(e); ok {
			m.method = method
			continue
		}
		if texts, ok := p.texts(e, 0); ok {
			m.paths = append(m.paths, texts...)
			continue
		}
		inner, ok := p.nested(e)
		switch {
		case ok && inner.method != "" && len(nodes) > 1: // one matcher per method: only one method fits here
			m.opaque = true
		case ok:
			m.paths = append(m.paths, inner.paths...)
			m.method, m.opaque = m.method+inner.method, m.opaque || inner.opaque
		case !elsewhere(e):
			m.opaque = true
		}
	}
	return m
}

// nested reads a call or an object that makes a matcher.
func (p *project) nested(e expr) (matcher, bool) {
	var name string
	switch e.node.Kind() {
	case kindCall:
		name = e.file.field(e.node, "name")
	case kindNew:
		name = e.file.field(e.node, "type")
	}
	if !slices.Contains(matcherFuncs, name) {
		return matcher{}, false
	}
	given := args(e.node)
	if name == "MvcRequestMatcher" && len(given) == 2 {
		given = given[1:]
	}
	if name == "AntPathRequestMatcher" && len(given) == 2 {
		if method, ok := p.texts(expr{file: e.file, class: e.class, node: given[1]}, 0); ok && len(method) == 1 {
			m := p.matcherOf(e, given[:1])
			m.method = method[0]
			return m, true
		}
	}
	return p.matcherOf(e, given), true
}

// elsewhere reports whether a matcher of the libraries never chooses a route of a controller: static files, the
// endpoints of Actuator, the console of H2, inner forwards and the preflight requests of a browser.
func elsewhere(e expr) bool {
	text := e.file.text(e.node)
	for _, known := range []string{"PathRequest.", "EndpointRequest.", "DispatcherType.", "CorsUtils::"} {
		if strings.HasPrefix(text, known) {
			return true
		}
	}
	return slices.Contains([]string{"FORWARD", "ERROR", "INCLUDE", "ASYNC"}, text)
}

// httpMethod reads HttpMethod.POST, or POST with a static import.
func httpMethod(e expr) (string, bool) {
	text := e.file.text(e.node)
	name, qualified := strings.CutPrefix(text, "HttpMethod.")
	if !qualified && !slices.Contains(e.file.statics, "HttpMethod") {
		return "", false
	}
	known := []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE"}
	return name, slices.Contains(known, name)
}

func segments(path string) []string {
	path, _, _ = strings.Cut(path, "?")
	return strings.Split(strings.Trim(path, "/"), "/")
}

// antMatch reports whether a route fits an Ant pattern, segment by segment. A parameter of the route is any value, so
// only a wildcard or another parameter fits it.
func antMatch(pattern, route []string) bool {
	if len(pattern) == 0 {
		return len(route) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(route); i++ {
			if antMatch(pattern[1:], route[i:]) {
				return true
			}
		}
		return false
	}
	return len(route) > 0 && segmentMatch(pattern[0], route[0]) && antMatch(pattern[1:], route[1:])
}

func segmentMatch(pattern, segment string) bool {
	switch {
	case pattern == segment, pattern == "*" && segment != "", strings.HasPrefix(pattern, "{") && segment != "":
		return true
	case strings.HasPrefix(segment, "{"):
		return false
	}
	return wildcard(pattern, segment)
}

// wildcard matches "*" with any text and "?" with one character.
func wildcard(pattern, s string) bool {
	if pattern == "" {
		return s == ""
	}
	if pattern[0] == '*' {
		return wildcard(pattern[1:], s) || s != "" && wildcard(pattern, s[1:])
	}
	return s != "" && (pattern[0] == '?' || pattern[0] == s[0]) && wildcard(pattern[1:], s[1:])
}

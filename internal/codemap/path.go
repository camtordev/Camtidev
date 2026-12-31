package codemap

import (
	"path"
	"regexp"
	"strings"
)

var (
	colonParam  = regexp.MustCompile(`:(\w+)(?:\([^)]*\))?[?*+]?`)
	pyParam     = regexp.MustCompile(`<(?:[\w.]+(?:\([^)]*\))?:)?(\w+)>`)
	fileParam   = regexp.MustCompile(`\[{1,2}(?:\.\.\.)?(\w+)\]{1,2}`)
	braceParam  = regexp.MustCompile(`\{(\w+)[^{}/]*(?:\{[^{}]*\})?[^{}/]*\}`)
	regexGroup  = regexp.MustCompile(`\(\?P<(\w+)>(?:[^()]|\([^()]*\))*\)`)
	anyParam    = regexp.MustCompile(`\{\w+\}`)
	interpolate = regexp.MustCompile(`\$\{[^}]*\}|\{\{.*?\}\}|<%=.*?%>|#\{[^}]*\}`)
)

// cleanPath writes a route the same way for every framework: "/users/{id}/edit".
func cleanPath(p string) string {
	p = regexGroup.ReplaceAllString(p, "{$1}")
	p = pyParam.ReplaceAllString(p, "{$1}")
	p = fileParam.ReplaceAllString(p, "{$1}")
	p = colonParam.ReplaceAllString(p, "{$1}")
	p = braceParam.ReplaceAllString(p, "{$1}")
	p = strings.NewReplacer("^", "", "$", "", `\`, "", "(.:format)", "").Replace(p)
	p = path.Clean("/" + p)
	return p
}

// shape is a route without the names of its parameters: two routes with the same shape are the same one.
func shape(p string) string { return anyParam.ReplaceAllString(cleanPath(p), "{}") }

// concretePath reads a link of a template: its changing parts become a parameter.
func concretePath(s string) string {
	s = interpolate.ReplaceAllString(s, "{id}")
	s, _, _ = strings.Cut(s, "#")
	s, _, _ = strings.Cut(s, "?")
	return s
}

func join(parts ...string) string {
	return path.Clean("/" + strings.Join(parts, "/"))
}

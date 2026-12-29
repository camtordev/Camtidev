package phpcheck

import (
	"regexp"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// keepText notes the text that a variable takes; one that takes two different ones, or anything else, holds none.
func (p *page) keepText(name variable, right *ts.Node) {
	text := literal(p.text(right))
	if before, ok := p.held[name]; ok && before != text {
		text = ""
	}
	p.held[name] = text
}

// constant returns the text of an expression that is always the same one: the text itself or a variable that holds it.
func (p *page) constant(n *ts.Node) string {
	if n != nil && n.Kind() == "argument" && len(named(n)) == 1 {
		n = named(n)[0]
	}
	if n = unparen(n); n != nil && n.Kind() == "variable_name" {
		return p.held[p.variable(n)]
	}
	return literal(p.text(n))
}

var (
	emails    = []string{"ana@example.com", "luis@ejemplo.net", "info@site.org"}
	notEmails = []string{"ana", "ana@", "@example.com", "example.com", "123"}
)

// asksEmail reports whether a pattern is the way of a project to ask for an email address, by what it does and not by
// how it is written: it takes addresses and refuses what is almost one.
func asksEmail(pattern string) bool {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	for _, text := range emails {
		if !re.MatchString(text) {
			return false
		}
	}
	for _, text := range notEmails {
		if re.MatchString(text) {
			return false
		}
	}
	return true
}

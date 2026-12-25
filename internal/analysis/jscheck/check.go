package jscheck

import (
	"regexp"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// check reads a call that says yes or no about a field: a function of the project, a method of a text or one of the
// library validator.
func (r *reader) check(f *frame, n *ts.Node, good bool, level refusal) {
	if in := r.call(f, n); in != nil {
		r.outcome(in, "", good, level)
		return
	}
	on, name := f.mod.callee(n)
	given := args(n)
	if len(given) == 0 {
		return
	}
	if name == "Boolean" && on == nil {
		r.test(f, given[0], good, level)
		return
	}
	if on == nil || library.MatchString(f.mod.text(on)) {
		if v := r.value(f, given[0], 0); v.kind == field {
			r.validator(f, n, name, v.field, good, level)
		}
		return
	}
	in, pattern := r.value(f, on, 0), given[0]
	if name == "test" {
		in, pattern = r.value(f, given[0], 0), on
	}
	if in.kind != field {
		return
	}
	switch name {
	case "includes":
		if good && f.mod.sign(pattern) {
			r.add(f, in.field, model.RuleEmail, "", n)
		}
	case "match", "test":
		r.pattern(f, n, in.field, pattern, good, level)
	}
}

// library matches the name that the projects give to the library validator.
var library = regexp.MustCompile(`(?i)^validator(js)?$`)

// sign reports whether a text is the "@" of an email.
func (m *module) sign(n *ts.Node) bool {
	text, _ := m.literal(n)
	return text == "@"
}

// validator reads a function of the library validator, or one of the same name that is not of the project.
func (r *reader) validator(f *frame, n *ts.Node, name, in string, good bool, level refusal) {
	if !good {
		if name == "isEmpty" {
			r.required(f, in, n, level)
		}
		return
	}
	given := args(n)
	switch {
	case name == "isEmail":
		r.add(f, in, model.RuleEmail, "", n)
	case classes[name] != "" && len(given) == 1:
		r.add(f, in, model.RulePattern, classes[name], n)
	case name == "isLength" && len(given) == 2 && bare(given[1]).Kind() == "object":
		limits, _ := f.mod.members(bare(given[1]))
		for _, l := range limits {
			if limit, ok := r.space.number(f.mod, l.value); ok && limitOp[l.name] != "" {
				r.bound(f, in, limitOp[l.name], limit, n, level)
			}
		}
	}
}

var (
	// classes are the patterns of the functions of the library that check every character.
	classes = map[string]string{"isAlphanumeric": "^[A-Za-z0-9]+$", "isAlpha": "^[A-Za-z]+$"}
	// limitOp are the comparisons of the options of isLength.
	limitOp = map[string]string{"min": ">=", "max": "<="}
)

// looksEmail matches the expressions that projects write for an email: something, "@", something, a dot.
var looksEmail = regexp.MustCompile(`@.*(\\\.|\[\.\])`)

// pattern reads a regular expression that a field must match, or must not.
func (r *reader) pattern(f *frame, at *ts.Node, in string, n *ts.Node, good bool, level refusal) {
	e := r.space.eval(entity{f.mod, bare(n)}, 0)
	if !e.known() || e.node == nil || e.node.Kind() != "regex" {
		return
	}
	text, flags := e.mod.text(e.node.ChildByFieldName("pattern")), e.mod.text(e.node.ChildByFieldName("flags"))
	switch {
	case !good:
		// The empty text must not match, so that the field needs a value.
		if re, err := regexp.Compile(text); err == nil && re.MatchString("") {
			r.required(f, in, at, level)
		}
	case looksEmail.MatchString(text):
		r.add(f, in, model.RuleEmail, "", at)
	case strings.Trim(flags, "ug") == "":
		r.add(f, in, model.RulePattern, strings.ReplaceAll(text, `\/`, "/"), at)
	}
}

// outcome reads what must be true for a function of the project to return a true or a false value, as good says: the
// conditions of its first returns and the value of the last one. part is the property to look at when it returns an
// object, or "".
func (r *reader) outcome(f *frame, part string, good bool, level refusal) {
	b := f.fn.ChildByFieldName("body")
	if b == nil {
		return
	}
	if b.Kind() != "statement_block" {
		r.test(f, f.mod.part(b, part), good, level)
		return
	}
	list := named(b)
	for i, s := range list {
		switch s.Kind() {
		case "return_statement":
			r.test(f, f.mod.part(first(named(s)), part), good, level)
			return
		case "if_statement":
			if !r.early(f, s, list[i+1:], part, good, level) {
				return
			}
		case "lexical_declaration", "variable_declaration", "expression_statement", "function_declaration":
		default:
			return
		}
	}
}

// early reads an if of a function that says yes or no, and reports whether what comes after it matters too. rest are
// the statements after it.
func (r *reader) early(f *frame, n *ts.Node, rest []*ts.Node, part string, good bool, level refusal) bool {
	test, alternative := n.ChildByFieldName("condition"), n.ChildByFieldName("alternative")
	if alternative != nil {
		rest = statements(alternative)
	}
	returned, ok := f.mod.returns(statements(n.ChildByFieldName("consequence")), part)
	other, otherOK := f.mod.returns(rest, part)
	switch {
	case ok && returned != good:
		r.test(f, test, false, level)
		return alternative == nil
	case ok && otherOK && other != good:
		r.test(f, test, true, level)
	}
	return false
}

// returns reports whether a branch only returns a value that is always true or always false.
func (m *module) returns(branch []*ts.Node, part string) (truth, ok bool) {
	if len(branch) != 1 || branch[0].Kind() != "return_statement" {
		return false, false
	}
	v := bare(first(named(branch[0])))
	if part != "" {
		if v == nil || v.Kind() != "object" {
			return false, false
		}
		if _, whole := m.members(v); !whole {
			return false, false
		}
		v = m.part(v, part)
	}
	if m.nothing(v) {
		return v != nil && v.Kind() == "array", true
	}
	switch v.Kind() {
	case "true", "string", "number", "object", "array":
		return true, true
	}
	return false, false
}

// part returns a property of an object written in the code, or nil; without a name, the expression itself.
func (m *module) part(n *ts.Node, name string) *ts.Node {
	n = bare(n)
	if name == "" || n == nil {
		return n
	}
	if n.Kind() == "object" {
		all, _ := m.members(n)
		for _, p := range all {
			if p.name == name {
				return bare(p.value)
			}
		}
	}
	return nil
}

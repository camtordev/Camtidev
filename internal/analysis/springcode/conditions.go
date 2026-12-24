package springcode

import (
	"regexp"
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// decisive returns the parts of a condition that make it true by themselves, when what goes with them in an "and" is
// only a check that accepts: a value that is there, or another record than the one being edited.
func (m *method) decisive(n *ts.Node, accepts func(*ts.Node) bool) []*ts.Node {
	n = unparen(n)
	if n == nil {
		return nil
	}
	if n.Kind() != "binary_expression" {
		return []*ts.Node{n}
	}
	left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
	switch m.file.field(n, "operator") {
	case "||":
		return append(m.decisive(left, accepts), m.decisive(right, accepts)...)
	case "&&":
		var out []*ts.Node
		if m.accepted(right, accepts) {
			out = m.decisive(left, accepts)
		}
		if m.accepted(left, accepts) {
			out = append(out, m.decisive(right, accepts)...)
		}
		return out
	}
	return []*ts.Node{n}
}

func (m *method) accepted(n *ts.Node, accepts func(*ts.Node) bool) bool {
	n = unparen(n)
	if n.Kind() == "binary_expression" && m.file.field(n, "operator") == "&&" {
		return m.accepted(n.ChildByFieldName("left"), accepts) && m.accepted(n.ChildByFieldName("right"), accepts)
	}
	return accepts(n)
}

var present = regexp.MustCompile(`^(?s:.*)!=\s*null$|^!\s*[\w.()]+\.(isEmpty|isBlank)\(\)$|` +
	`^!\s*(StringUtils|ObjectUtils)\.is(Empty|Blank)\(|^StringUtils\.(hasText|hasLength|isNotBlank|isNotEmpty)\(|` +
	`^Objects\.nonNull\(`)

// isPresent reports whether a condition only says that a value is there.
func (m *method) isPresent(n *ts.Node) bool { return present.MatchString(m.file.text(n)) }

// negated drops a "!" and reports whether there was one.
func (m *method) negated(n *ts.Node) (*ts.Node, bool) {
	n = unparen(n)
	if n.Kind() == "unary_expression" && m.file.field(n, "operator") == "!" {
		return unparen(n.ChildByFieldName("operand")), true
	}
	return n, false
}

var (
	// rejecting are the calls that tell a form that a value is wrong.
	rejecting = regexp.MustCompile(`^(rejectValue|reject|addError)$`)
	// telling are the calls that leave a message for the page.
	telling = regexp.MustCompile(`^(addAttribute|addFlashAttribute|addObject|put|sendError)$`)
	// failure is a text about a value that cannot be accepted.
	failure = regexp.MustCompile(`(?i)error|exist|already|taken|duplicat|conflict|in_?use|unprocessable|bad_?request|` +
		`invalid|fail`)
)

// statements are the ones of a branch, without the ones inside other conditions.
func statements(branch *ts.Node) []*ts.Node {
	if branch == nil {
		return nil
	}
	if branch.Kind() == kindBlock {
		return named(branch)
	}
	return []*ts.Node{branch}
}

// rejects reports whether a branch refuses the request: it throws, marks the form as wrong, or answers with a text
// about a failure. found is the variable with the record that the condition found, "" without one: a branch that uses
// it to answer does something with the record, such as signing in.
func (m *method) rejects(branch *ts.Node, found string) bool {
	uses := false
	each(branch, kindIdentifier, func(n *ts.Node) { uses = uses || found != "" && m.file.text(n) == found })
	for _, s := range statements(branch) {
		if s.Kind() == "throw_statement" {
			return true
		}
		if s.Kind() == "expression_statement" && m.calls(s, rejecting) {
			return true
		}
		answers := s.Kind() == "return_statement" || s.Kind() == "expression_statement" && m.calls(s, telling)
		if answers && !uses && failure.MatchString(m.file.text(s)) {
			return true
		}
	}
	return false
}

// stops reports whether a branch does something about a condition: it leaves the method or leaves a message.
func (m *method) stops(branch *ts.Node) bool {
	return slices.ContainsFunc(statements(branch), func(s *ts.Node) bool {
		return s.Kind() == "throw_statement" || s.Kind() == "return_statement" ||
			m.calls(s, rejecting) || m.calls(s, telling)
	})
}

// calls reports whether the call of a statement has a name.
func (m *method) calls(statement *ts.Node, name *regexp.Regexp) bool {
	return slices.ContainsFunc(named(statement), func(n *ts.Node) bool {
		return n.Kind() == kindCall && name.MatchString(m.file.field(n, "name"))
	})
}

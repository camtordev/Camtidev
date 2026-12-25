package phpcheck

import (
	"regexp"
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// failureName matches the variables where a script keeps why it refuses a form.
var failureName = regexp.MustCompile(`(?i)err|invalid|warn|fail`)

// condition reads an if: the one whose block refuses the form says what is wrong, and the one whose else does it says
// what is right.
func (p *page) condition(n *ts.Node) {
	test := n.ChildByFieldName("condition")
	if p.refuses(n.ChildByFieldName("body")) {
		p.test(test, false)
		return
	}
	other := n.ChildByFieldName("alternative")
	if other == nil || other.Kind() != "else_clause" {
		return
	}
	if p.refuses(other.ChildByFieldName("body")) {
		p.test(test, true)
		return
	}
	p.repeated(test, true) // a repeated field has no other use, whatever its messages are called
}

// refuses reports whether a block, without the ones inside it, ends the script or notes an error.
func (p *page) refuses(block *ts.Node) bool {
	for _, s := range named(block) {
		if s.Kind() == "exit_statement" {
			return true
		}
		if s.Kind() != "expression_statement" {
			continue
		}
		for _, e := range named(s) {
			switch e.Kind() {
			case "throw_expression":
				return true
			case "function_call_expression":
				if f := p.called(e); f == "die" || f == "exit" {
					return true
				}
			case "assignment_expression", "augmented_assignment_expression":
				if failureName.MatchString(p.text(e.ChildByFieldName("left"))) {
					return true
				}
			}
		}
	}
	return false
}

// test reads the parts of a condition that decide alone: the ones of an "or" that refuses, the ones of an "and" that
// accepts. good says which of both it is.
func (p *page) test(n *ts.Node, good bool) {
	if n == nil {
		return
	}
	parts := named(n)
	switch n.Kind() {
	case "parenthesized_expression":
		if len(parts) == 1 {
			p.test(parts[0], good)
		}
	case "unary_op_expression":
		if strings.HasPrefix(p.text(n), "!") && len(parts) == 1 {
			p.test(parts[0], !good)
		}
	case "function_call_expression":
		p.call(n, good)
	case "binary_expression":
		left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
		switch op := strings.ToLower(p.text(n.ChildByFieldName("operator"))); op {
		case "||", "or", "&&", "and":
			if good == (op == "&&" || op == "and") {
				p.test(left, good)
				p.test(right, good)
			}
		default:
			p.compare(n, left, op, right, good)
		}
	}
}

// compare reads a comparison of the length of a field, of a field with nothing, or of two fields.
func (p *page) compare(n, left *ts.Node, op string, right *ts.Node, good bool) {
	if p.repeated(n, good) {
		return
	}
	if limit, err := strconv.Atoi(p.text(right)); err == nil {
		if in := p.length(left); in != "" {
			p.bound(in, op, limit, good, line(n))
		}
		return
	}
	in, empty := p.input(left), p.text(right) == "''" || p.text(right) == `""`
	if equal := strings.HasPrefix(op, "=="); in != "" && empty && equal != good && (equal || op[0] == '!') {
		p.add(in, model.RuleRequired, "", n)
	}
}

// length returns the field that a call measures.
func (p *page) length(n *ts.Node) string {
	if n.Kind() != "function_call_expression" {
		return ""
	}
	if f := p.called(n); f != "strlen" && f != "mb_strlen" {
		return ""
	}
	return p.only(args(n)[:min(1, len(args(n)))])
}

// opposite is the comparison that holds when another does not.
var opposite = map[string]string{"<": ">=", "<=": ">", ">": "<=", ">=": "<", "==": "!=", "===": "!=", "!=": "==",
	"!==": "=="}

// bound adds the limit of a length.
func (p *page) bound(in, op string, limit int, good bool, at int) {
	if !good {
		op = opposite[op]
	}
	lowest, highest := -1, -1
	switch op {
	case "<":
		highest = limit - 1
	case "<=":
		highest = limit
	case ">":
		lowest = limit + 1
	case ">=":
		lowest = limit
	case "==", "===":
		lowest, highest = limit, limit
	}
	if lowest == 1 {
		p.rules = append(p.rules, rule{in, model.RuleRequired, "", at})
	} else if lowest > 1 {
		p.rules = append(p.rules, rule{in, model.RuleMinLength, strconv.Itoa(lowest), at})
	}
	if highest > 0 {
		p.rules = append(p.rules, rule{in, model.RuleMaxLength, strconv.Itoa(highest), at})
	}
}

// classes are the patterns of the functions of PHP that check every character.
var classes = map[string]string{"ctype_digit": "^[0-9]+$", "ctype_alpha": "^[A-Za-z]+$",
	"ctype_alnum": "^[A-Za-z0-9]+$"}

// call reads a function that says yes or no about a field.
func (p *page) call(n *ts.Node, good bool) {
	given, name := args(n), p.called(n)
	if len(given) == 0 {
		return
	}
	in := p.input(given[0])
	switch {
	case name == "empty" && !good && in != "":
		p.add(in, model.RuleRequired, "", n)
	case good:
		p.accepts(n, name, in, given)
	}
}

// accepts reads a function that says that a field has the form that it needs.
func (p *page) accepts(n *ts.Node, name, in string, given []*ts.Node) {
	switch {
	case name == "filter_var" && in != "" && len(given) > 1 && p.text(given[1]) == "FILTER_VALIDATE_EMAIL":
		p.add(in, model.RuleEmail, "", n)
	case classes[name] != "" && in != "":
		p.add(in, model.RulePattern, classes[name], n)
	case name == "preg_match" && len(given) > 1:
		if in, pattern := p.input(given[1]), undelimited(literal(p.text(given[0]))); in != "" && pattern != "" {
			p.add(in, model.RulePattern, pattern, n)
		}
	}
}

// undelimited returns a regular expression of PHP without its delimiters, or "" when it has options that change it.
func undelimited(pattern string) string {
	if len(pattern) < 3 || !strings.ContainsRune("/#~@%", rune(pattern[0])) {
		return ""
	}
	end := strings.LastIndexByte(pattern, pattern[0])
	if options := pattern[end+1:]; end == 0 || options != "" && options != "u" {
		return ""
	}
	return strings.ReplaceAll(pattern[1:end], `\`+pattern[:1], pattern[:1])
}

func (p *page) add(in string, kind model.RuleKind, value string, at *ts.Node) {
	p.rules = append(p.rules, rule{in, kind, value, line(at)})
}

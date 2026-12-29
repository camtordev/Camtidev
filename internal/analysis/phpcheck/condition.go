package phpcheck

import (
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// condition reads an if: the one whose block refuses the form says what is wrong, and the one whose else does it says
// what is right.
func (p *page) condition(n *ts.Node) {
	defer p.withoutDoubt(n, len(p.rules))
	test := n.ChildByFieldName("condition")
	body, other := p.refuses(n.ChildByFieldName("body")), n.ChildByFieldName("alternative")
	if other == nil || other.Kind() != "else_clause" {
		if body != accepts {
			p.test(test, false)
		}
		return
	}
	switch otherwise := p.refuses(other.ChildByFieldName("body")); {
	case body > otherwise || body == refused:
		p.test(test, false)
	case otherwise > body:
		p.test(test, true)
	default:
		p.repeated(test, true) // a repeated field has no other use, whatever its messages are called
	}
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
		if !p.outcome(n, good) {
			p.call(n, good)
		}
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
	if p.repeated(n, good) || p.answered(left, op, right, good) {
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

// answered reads a call compared with true or false, as valid($name) === false, and reports whether it is one.
func (p *page) answered(left *ts.Node, op string, right *ts.Node, good bool) bool {
	answer, equal := strings.ToLower(p.text(right)), strings.HasPrefix(op, "==")
	if left.Kind() != "function_call_expression" || answer != "true" && answer != "false" ||
		!equal && !strings.HasPrefix(op, "!=") {
		return false
	}
	p.test(left, (answer == "true") == (equal == good))
	return true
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
		p.addAt(in, model.RuleRequired, "", at)
	} else if lowest > 1 {
		p.addAt(in, model.RuleMinLength, strconv.Itoa(lowest), at)
	}
	if highest > 0 {
		p.addAt(in, model.RuleMaxLength, strconv.Itoa(highest), at)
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
		p.approves(n, name, in, given)
	}
}

// approves reads a function that says that a field has the form that it needs.
func (p *page) approves(n *ts.Node, name, in string, given []*ts.Node) {
	switch {
	case name == "filter_var" && in != "" && len(given) > 1 && p.text(given[1]) == "FILTER_VALIDATE_EMAIL":
		p.add(in, model.RuleEmail, "", n)
	case classes[name] != "" && in != "":
		p.add(in, model.RulePattern, classes[name], n)
	case name == "preg_match" && len(given) > 1:
		if in, pattern := p.input(given[1]), undelimited(p.constant(given[0])); in != "" && pattern != "" {
			p.add(in, model.RulePattern, pattern, n)
			if asksEmail(pattern) {
				p.add(in, model.RuleEmail, "", n)
			}
		}
	}
}

// undelimited returns a regular expression of PHP without its delimiters, or "" when it has options that change it.
func undelimited(pattern string) string {
	pattern = strings.ReplaceAll(pattern, `\\`, `\`) // PHP reads both in a text as one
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
	p.addAt(in, kind, value, line(at))
}

func (p *page) addAt(in string, kind model.RuleKind, value string, line int) {
	p.rules = append(p.rules, rule{in, kind, value, line, p.file})
}

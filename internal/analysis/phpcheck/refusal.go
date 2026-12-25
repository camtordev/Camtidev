package phpcheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// refusal is how surely a block refuses the form.
type refusal int

const (
	accepts refusal = iota
	// leaves is a block that only answers and ends the script: it may also be the end of a page that went well.
	leaves
	// refused is a block that notes an error or throws it.
	refused
)

var (
	// failureName matches the variables where a script keeps why it refuses a form: $errors, $name_err, $emailErr, but
	// not $referrer or $override.
	failureName = regexp.MustCompile(`(?i:error|invalid|warn|fail|err(?:s|msg|_|\d|\W|$))|(?:^|[^A-Za-z])err|Err`)
	// nothing matches the values that clear a variable.
	nothing = regexp.MustCompile(`(?i)^(?:''|""|false|null|0|\[\s*\]|array\(\s*\))$`)
	// answers matches the functions that only say something to who sent the form.
	answers = regexp.MustCompile(`(?i)^(?:die|exit|header|printf?|http_response_code|session_start|json_encode)$|` +
		`redirect|error|alert|message|msg|flash|show|fail`)
	wentWell = regexp.MustCompile(`(?i)success|[eé]xito`)
	// control matches the names that the buttons of a form send.
	control = regexp.MustCompile(`(?i)submit|btn|button|send|enviar|save|guardar|action|accion|login|sign|regist|` +
		`^(?:add|create|update|edit|upload|ok|go)`)
)

// refuses reports whether a block, without the ones inside it, notes an error or ends the script without doing anything
// else.
func (p *page) refuses(block *ts.Node) refusal {
	if block == nil {
		return accepts
	}
	statements := named(block)
	if k := block.Kind(); strings.HasSuffix(k, "_statement") && k != "compound_statement" {
		statements = []*ts.Node{block} // without braces
	}
	ends, plain := false, !wentWell.MatchString(p.text(block))
	for _, s := range statements {
		switch s.Kind() {
		case "exit_statement":
			ends = true
		case "echo_statement", "text_interpolation", "empty_statement":
		case "expression_statement":
			for _, e := range named(s) {
				if p.notes(e) {
					return refused
				}
				ends = ends || p.ends(e)
				plain = plain && p.onlyAnswers(e)
			}
		default:
			plain = false
		}
	}
	if ends && plain {
		return leaves
	}
	return accepts
}

// notes reports whether an expression throws an error or keeps one.
func (p *page) notes(e *ts.Node) bool {
	switch e.Kind() {
	case "throw_expression":
		return true
	case "assignment_expression", "augmented_assignment_expression":
		left := p.text(e.ChildByFieldName("left"))
		return failureName.MatchString(left) && p.seen(left) &&
			!nothing.MatchString(p.text(e.ChildByFieldName("right")))
	}
	return false
}

// seen reports whether who calls a function sees what it writes in a variable: a global one, a parameter by reference
// or the session. In a page all are seen.
func (p *page) seen(target string) bool {
	name := variableName.FindString(target)
	return !p.inFunction || strings.HasPrefix(name, "$_") || slices.Contains(p.shared, name) ||
		len(p.scopes) > 0 && slices.Contains(p.scopes[0].shared, name)
}

var variableName = regexp.MustCompile(`^\$\w+`)

func (p *page) ends(e *ts.Node) bool {
	return e.Kind() == "function_call_expression" && slices.Contains([]string{"die", "exit"}, p.called(e))
}

// onlyAnswers reports whether an expression does nothing but say something: it neither writes nor asks for data.
func (p *page) onlyAnswers(e *ts.Node) bool {
	only := true
	walk(e, func(n *ts.Node) {
		switch n.Kind() {
		case "function_call_expression", "member_call_expression", "scoped_call_expression":
			only = only && (answers.MatchString(p.called(n)) || cleaners.MatchString(p.called(n)))
		case "object_creation_expression":
			only = false
		}
	})
	return only
}

// withoutDoubt drops from the rules added since the first ones the required fields that the page only asks for when
// another field is filled in, the old password beside a new one, or when another one has not been accepted yet.
func (p *page) withoutDoubt(n *ts.Node, first int) {
	if len(p.rules) == first {
		return
	}
	nested, before := p.onlyWithAnother(n), p.acceptedBefore(n)
	added := slices.DeleteFunc(slices.Clone(p.rules[first:]), func(r rule) bool {
		return r.kind == model.RuleRequired && (nested || slices.ContainsFunc(before, func(fields []string) bool {
			return !slices.Contains(fields, r.field)
		}))
	})
	p.rules = append(p.rules[:first], added...)
}

func (p *page) onlyWithAnother(n *ts.Node) bool {
	for up := n.Parent(); up != nil; up = up.Parent() {
		body, other := up.ChildByFieldName("body"), up.ChildByFieldName("alternative")
		if up.Kind() != "if_statement" || body == nil || n.StartByte() < body.StartByte() ||
			n.EndByte() > body.EndByte() {
			continue
		}
		if other != nil && p.refuses(other.ChildByFieldName("body")) != accepts {
			continue // the other field is required too
		}
		if p.filled(up.ChildByFieldName("condition")) {
			return true
		}
	}
	return false
}

// filled reports whether a condition asks that the user filled in a field.
func (p *page) filled(n *ts.Node) bool {
	n = unparen(n)
	if n == nil {
		return false
	}
	in := ""
	switch n.Kind() {
	case "unary_op_expression":
		parts := named(n)
		if len(parts) == 1 && parts[0].Kind() == "function_call_expression" && p.called(parts[0]) == "empty" {
			in = p.only(args(parts[0]))
		}
	case "binary_expression":
		left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
		switch p.text(n.ChildByFieldName("operator")) {
		case "&&", "and":
			return p.filled(left) || p.filled(right)
		case "!=", "!==":
			if nothing.MatchString(p.text(right)) {
				in = p.input(left)
			}
		}
	}
	return in != "" && !control.MatchString(in)
}

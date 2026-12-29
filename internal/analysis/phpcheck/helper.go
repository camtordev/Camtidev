package phpcheck

import (
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// inside returns the page of the code of a function that gets some field, with its parameters, or nil. Only the
// functions that a page calls are followed, not the ones that these call.
func (p *page) inside(call *ts.Node) (*page, *ts.Node) {
	if p.library == nil || call.Kind() != "function_call_expression" {
		return nil, nil
	}
	fn, ok := p.library.find(p.file.Rel, p.called(call))
	if !ok {
		return nil, nil
	}
	q := &page{file: fn.file, vars: map[variable]string{}, held: map[variable]string{}, inFunction: true}
	q.scopes = scopesOf(fn.file, fn.node)
	given, some := args(call), false
	for i, param := range named(fn.node.ChildByFieldName("parameters")) {
		name := param.ChildByFieldName("name")
		if param.Kind() != "simple_parameter" || i >= len(given) {
			break
		}
		if param.ChildByFieldName("reference_modifier") != nil {
			q.shared = append(q.shared, q.text(name))
		}
		if in := p.input(given[i]); in != "" {
			q.vars[q.variable(name)], some = in, true
		}
	}
	if !some {
		return nil, nil
	}
	walk(fn.node, func(n *ts.Node) {
		if n.Kind() == "assignment_expression" {
			q.assign(n.ChildByFieldName("left"), n.ChildByFieldName("right"))
		}
	})
	return q, fn.node
}

// helped reads a call that is a statement: the function itself refuses the form.
func (p *page) helped(call *ts.Node) {
	if up := call.Parent(); up == nil || up.Kind() != "expression_statement" {
		return
	}
	q, fn := p.inside(call)
	if q == nil {
		return
	}
	walk(fn.ChildByFieldName("body"), func(n *ts.Node) {
		if n.Kind() == "if_statement" || n.Kind() == "else_if_clause" {
			q.condition(n)
		}
	})
	first := len(p.rules)
	p.rules = append(p.rules, q.rules...)
	p.withoutDoubt(call, first)
}

// outcome reads a call to a function of the project in a condition: what must be true for it to return a true
// value or a false one, as good says. It reports whether it is one.
func (p *page) outcome(call *ts.Node, good bool) bool {
	q, fn := p.inside(call)
	if q == nil {
		return false
	}
	q.answers(named(fn.ChildByFieldName("body")), good)
	p.rules = append(p.rules, q.rules...)
	return true
}

// answers reads the statements of a function that answers yes or no.
func (p *page) answers(list []*ts.Node, good bool) {
	for i, s := range list {
		switch s.Kind() {
		case "expression_statement", "global_declaration":
		case "return_statement":
			p.answer(list[:i], s, good)
			return
		case "if_statement":
			sets := i == len(list)-2 && list[i+1].Kind() == "return_statement" && p.sets(s, list[i+1])
			if !sets && !p.early(s, list[i+1:], good) {
				return
			}
		default:
			return
		}
	}
}

// sets reports whether an if gives its value to the variable that the function returns after it.
func (p *page) sets(n, last *ts.Node) bool {
	value := unparen(first(named(last)))
	if value == nil || value.Kind() != "variable_name" {
		return false
	}
	_, ok := p.given(n, p.text(value))
	return ok
}

// answer reads the last value of a function: a condition, or the variable that an if before it sets to true or false.
func (p *page) answer(before []*ts.Node, last *ts.Node, good bool) {
	value := unparen(first(named(last)))
	if value == nil {
		return
	}
	if value.Kind() != "variable_name" {
		p.test(value, good)
		return
	}
	if len(before) == 0 {
		return
	}
	n := before[len(before)-1]
	if yes, ok := p.given(n, p.text(value)); ok {
		p.test(n.ChildByFieldName("condition"), yes == good)
	}
}

// given returns what an if gives to a variable when its condition holds, if its else gives it the opposite.
func (p *page) given(n *ts.Node, name string) (yes, ok bool) {
	other := n.ChildByFieldName("alternative")
	if n.Kind() != "if_statement" || other == nil || other.Kind() != "else_clause" {
		return false, false
	}
	set := func(branch *ts.Node) (bool, bool) {
		list := block(branch)
		if len(list) != 1 || list[0].Kind() != "expression_statement" {
			return false, false
		}
		e := first(named(list[0]))
		if e == nil || e.Kind() != "assignment_expression" || p.text(e.ChildByFieldName("left")) != name {
			return false, false
		}
		return p.truth(e.ChildByFieldName("right"))
	}
	yes, ok = set(n.ChildByFieldName("body"))
	no, otherOK := set(other.ChildByFieldName("body"))
	return yes, ok && otherOK && yes != no
}

// early reads an if of a function that answers yes or no, and reports whether what comes after it matters too.
func (p *page) early(n *ts.Node, rest []*ts.Node, good bool) bool {
	test, other := n.ChildByFieldName("condition"), n.ChildByFieldName("alternative")
	if other != nil {
		if other.Kind() != "else_clause" {
			return false
		}
		rest = block(other.ChildByFieldName("body"))
	}
	yes, ok := p.returns(block(n.ChildByFieldName("body")))
	no, otherOK := p.returns(rest)
	switch {
	case ok && yes != good:
		p.test(test, false)
		return other == nil
	case ok && otherOK && no != good:
		p.test(test, true)
	}
	return false
}

// returns reports whether a branch only returns a value that is always true or always false.
func (p *page) returns(branch []*ts.Node) (truth, ok bool) {
	if len(branch) != 1 || branch[0].Kind() != "return_statement" {
		return false, false
	}
	return p.truth(first(named(branch[0])))
}

// truth returns whether a value written in the code counts as true.
func (p *page) truth(n *ts.Node) (truth, ok bool) {
	n = unparen(n)
	if n == nil {
		return false, true
	}
	switch text := strings.ToLower(p.text(n)); {
	case nothing.MatchString(text):
		return false, true
	case text == "true", slices.Contains([]string{"string", "encapsed_string", "integer"}, n.Kind()):
		return true, true
	}
	return false, false
}

func first(list []*ts.Node) *ts.Node {
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// block returns the statements of a branch, also of one without braces.
func block(n *ts.Node) []*ts.Node {
	if n != nil && strings.HasSuffix(n.Kind(), "_statement") && n.Kind() != "compound_statement" {
		return []*ts.Node{n}
	}
	return named(n)
}

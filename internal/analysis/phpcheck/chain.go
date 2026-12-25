package phpcheck

import (
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// acceptedBefore returns the fields that the conditions before n in its chain of if, elseif and else read, one list for
// each block that accepts the form: what comes after them is only asked when they do not hold. The conditions that only
// look at a button or at whether a field was sent are left out.
func (p *page) acceptedBefore(n *ts.Node) [][]string {
	var out [][]string
	note := func(branch *ts.Node) {
		if p.refuses(branch.ChildByFieldName("body")) != accepts {
			return
		}
		if fields := p.reads(branch.ChildByFieldName("condition")); len(fields) > 0 {
			out = append(out, fields)
		}
	}
	for up := n; up != nil; up = up.Parent() {
		chain := up.Parent()
		if up.Kind() != "else_if_clause" && up.Kind() != "else_clause" || chain == nil {
			continue
		}
		note(chain)
		for _, sibling := range named(chain) {
			if sibling.Kind() == "else_if_clause" && sibling.StartByte() < up.StartByte() {
				note(sibling)
			}
		}
	}
	return out
}

// reads returns the fields whose value a condition looks at, without the buttons.
func (p *page) reads(n *ts.Node) []string {
	if n == nil || n.Kind() == "function_call_expression" && p.called(n) == "isset" {
		return nil
	}
	if in := p.input(n); in != "" {
		if control.MatchString(in) {
			return nil
		}
		return []string{in}
	}
	var out []string
	for _, c := range named(n) {
		for _, in := range p.reads(c) {
			if !slices.Contains(out, in) {
				out = append(out, in)
			}
		}
	}
	return out
}

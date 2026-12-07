package treesitter

import (
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// groups joins the matches of a grouped query that share one element: the attributes of a JSX element come as
// one match each, and the facts are built once per element with "attr.<name>" variables.
type groups struct {
	order []uintptr
	byID  map[uintptr]*binding
}

func newGroups() *groups { return &groups{byID: map[uintptr]*binding{}} }

func (g *groups) add(q adapter.Query, b binding) {
	element, ok := b.nodes[q.Group]
	if !ok {
		return
	}
	id := element.Id()
	cur, seen := g.byID[id]
	if !seen {
		cur = &binding{vars: cloneVars(b.vars), nodes: b.nodes, first: element}
		for _, k := range []string{q.Attrs.Name, q.Attrs.Value} {
			delete(cur.vars, k)
		}
		g.byID[id] = cur
		g.order = append(g.order, id)
	}
	name, ok := b.vars[q.Attrs.Name]
	if !ok {
		return
	}
	value, hasValue := b.vars[q.Attrs.Value]
	if !hasValue {
		value = "true" // an attribute without a value, such as required
	}
	cur.vars["attr."+name] = trimQuotes(value)
}

func (g *groups) bindings() []binding {
	out := make([]binding, 0, len(g.order))
	for _, id := range g.order {
		out = append(out, *g.byID[id])
	}
	return out
}

func trimQuotes(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

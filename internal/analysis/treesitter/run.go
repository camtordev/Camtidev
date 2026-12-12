package treesitter

import (
	"strconv"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

func itoa(n int) string { return strconv.Itoa(n) }

// run applies one compiled query to a parsed file and returns the facts of its matches.
func run(f file, a adapter.Adapter, q adapter.Query, query *ts.Query, root *ts.Node) []analysis.Fact {
	qc := ts.NewQueryCursor()
	defer qc.Close()
	names := query.CaptureNames()
	matches := qc.Matches(query, root, f.src)
	var out []analysis.Fact
	groups := newGroups()
	for m := matches.Next(); m != nil; m = matches.Next() {
		b := bind(f, q, names, m)
		if b.first == nil {
			continue
		}
		if q.Group == "" {
			out = append(out, facts(f, a, q, b)...)
			continue
		}
		groups.add(q, b)
	}
	for _, b := range groups.bindings() {
		out = append(out, facts(f, a, q, b)...)
	}
	return out
}

// bind collects the captures of a match: the first capture of each name wins.
func bind(f file, q adapter.Query, names []string, m *ts.QueryMatch) binding {
	b := binding{vars: map[string]string{}, nodes: map[string]*ts.Node{}}
	for _, c := range m.Captures {
		name := names[c.Index]
		if _, seen := b.vars[name]; seen {
			continue
		}
		node := c.Node
		b.vars[name] = node.Utf8Text(f.src)
		b.nodes[name] = &node
		if b.first == nil {
			b.first = &node
		}
	}
	if q.Scope != nil {
		if from, ok := b.nodes[q.Scope.From]; ok {
			if name := scopeName(f, from, *q.Scope); name != "" {
				b.vars["scope"] = name
			}
		}
	}
	return b
}

// scopeName reads a field of the nearest ancestor of node with the type of the scope.
func scopeName(f file, node *ts.Node, s adapter.Scope) string {
	for n := node.Parent(); n != nil; n = n.Parent() {
		if n.Kind() != s.Type {
			continue
		}
		if field := n.ChildByFieldName(s.Field); field != nil {
			return field.Utf8Text(f.src)
		}
		return ""
	}
	return ""
}

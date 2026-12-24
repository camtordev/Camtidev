package treesitter

import (
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

func itoa(n int) string { return strconv.Itoa(n) }

// run applies one compiled query to a parsed file and returns the facts of its matches.
func run(f file, a adapter.Adapter, q adapter.Query, query compiledQuery, root *ts.Node) []analysis.Fact {
	found := bindings(f, q, query, root)
	if q.Variant != nil {
		classify(a, *q.Variant, found)
	}
	if q.Group != "" {
		groups := newGroups()
		for _, b := range found {
			groups.add(q, b)
		}
		found = groups.bindings()
	}
	var out []analysis.Fact
	for _, b := range found {
		out = append(out, facts(f, a, q, b)...)
	}
	return out
}

// bindings returns the matches of a query, without the ones outside its regions.
func bindings(f file, q adapter.Query, query compiledQuery, root *ts.Node) []binding {
	var inside map[uintptr]bool
	if q.Within != nil {
		inside = regions(f, *q.Within, query.within, root)
		if len(inside) == 0 {
			return nil
		}
	}
	qc := ts.NewQueryCursor()
	defer qc.Close()
	names := query.main.CaptureNames()
	matches := qc.Matches(query.main, root, f.src)
	var out []binding
	for m := matches.Next(); m != nil; m = matches.Next() {
		b := bind(f, q, names, m)
		if b.first == nil || q.Within != nil && !isEntry(b.nodes[q.Within.Node], inside) {
			continue
		}
		out = append(out, b)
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

// scopeName joins the names of the levels of the scope around node, or returns "" when one is missing.
func scopeName(f file, node *ts.Node, s adapter.Scope) string {
	levels := s.Levels()
	names := make([]string, len(levels))
	for i := len(levels) - 1; i >= 0; i-- {
		node = ancestor(node, levels[i].Type)
		if node == nil {
			return ""
		}
		field := node.ChildByFieldName(levels[i].Field)
		if field == nil {
			return ""
		}
		names[i] = field.Utf8Text(f.src)
	}
	return strings.Join(names, s.Sep)
}

// ancestor returns the nearest ancestor of node with a type, or nil.
func ancestor(node *ts.Node, kind string) *ts.Node {
	for n := node.Parent(); n != nil; n = n.Parent() {
		if n.Kind() == kind {
			return n
		}
	}
	return nil
}

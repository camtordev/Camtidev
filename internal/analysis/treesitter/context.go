package treesitter

import (
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// regions returns the ids of the nodes that the region query of a Within captures.
func regions(f file, w adapter.Within, query *ts.Query, root *ts.Node) map[uintptr]bool {
	qc := ts.NewQueryCursor()
	defer qc.Close()
	names := query.CaptureNames()
	matches := qc.Matches(query, root, f.src)
	out := map[uintptr]bool{}
	for m := matches.Next(); m != nil; m = matches.Next() {
		for _, c := range m.Captures {
			if names[c.Index] == w.Region {
				out[c.Node.Id()] = true
			}
		}
	}
	return out
}

// isEntry reports whether node is inside a region with no other node of its type in between.
func isEntry(node *ts.Node, inside map[uintptr]bool) bool {
	if node == nil {
		return false
	}
	for n := node.Parent(); n != nil; n = n.Parent() {
		if inside[n.Id()] {
			return true
		}
		if n.Kind() == node.Kind() {
			return false
		}
	}
	return false
}

// classify sets the variable "variant" of every binding from the values of the ones that share its node.
func classify(a adapter.Adapter, v adapter.Variant, found []binding) {
	values := map[uintptr][]string{}
	for _, b := range found {
		node, ok := b.nodes[v.By]
		if !ok {
			continue
		}
		for _, vars := range split(v.Split, b.vars) {
			if value, ok := render(v.Of, vars, a.Maps); ok {
				values[node.Id()] = append(values[node.Id()], value)
			}
		}
	}
	for _, b := range found {
		if node, ok := b.nodes[v.By]; ok {
			b.vars["variant"] = variantOf(v, values[node.Id()])
		}
	}
}

func variantOf(v adapter.Variant, values []string) string {
	for _, c := range v.Cases {
		if slices.ContainsFunc(c.Any, func(name string) bool { return slices.Contains(values, name) }) {
			return c.Name
		}
	}
	return v.Default
}

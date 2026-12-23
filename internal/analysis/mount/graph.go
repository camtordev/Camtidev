package mount

import (
	"sort"
	"strings"
)

// maxPrefixes bounds the prefixes of one node, so that a project that mounts a router in many places stays small.
const maxPrefixes = 8

// node is something routes hang from: a file ("app/routes.py"), a variable of a file ("app/auth.py#bp") or the
// root of the application (""), whose prefix is empty.
type node string

func fileNode(rel string) node { return node(rel) }

func varNode(rel, name string) node { return node(rel + "#" + name) }

// edge mounts a node under parent at path.
type edge struct {
	parent node
	path   string
}

// graph holds, for each node, the edges that mount it. A node without edges is mounted at the root.
type graph struct {
	in   map[node][]edge
	memo map[node][]string
}

func newGraph() *graph { return &graph{in: map[node][]edge{}, memo: map[node][]string{}} }

// mount records that child is mounted under parent at path; a node is never mounted under itself.
func (g *graph) mount(child, parent node, path string) {
	if child == parent || child == "" {
		return
	}
	for _, e := range g.in[child] {
		if e.parent == parent && e.path == path {
			return
		}
	}
	g.in[child] = append(g.in[child], edge{parent: parent, path: path})
}

func (g *graph) mounted(n node) bool { return len(g.in[n]) > 0 }

// prefixes returns the sorted, unique prefixes of n: every path from the root to it. A cycle adds nothing.
func (g *graph) prefixes(n node) []string {
	return g.walk(n, map[node]bool{})
}

func (g *graph) walk(n node, visiting map[node]bool) []string {
	if got, ok := g.memo[n]; ok {
		return got
	}
	edges := g.in[n]
	if n == "" || len(edges) == 0 {
		return []string{""}
	}
	if visiting[n] {
		return nil
	}
	visiting[n] = true
	set := map[string]bool{}
	for _, e := range edges {
		for _, p := range g.walk(e.parent, visiting) {
			set[joinPrefix(p, e.path)] = true
		}
	}
	delete(visiting, n)
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	if len(out) > maxPrefixes {
		out = out[:maxPrefixes]
	}
	g.memo[n] = out
	return out
}

// joinPrefix joins two prefixes with one "/" and a leading "/"; the empty prefix stays empty.
func joinPrefix(a, b string) string {
	var parts []string
	for _, s := range []string{a, b} {
		if s = strings.Trim(s, "/"); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "/" + strings.Join(parts, "/")
}

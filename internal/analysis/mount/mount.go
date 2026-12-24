package mount

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// Table tells, for each file of a project, the prefixes under which its routes are mounted.
type Table struct {
	files map[string]*fileMounts
	g     *graph
}

// fileMounts are the mounts of one file: def is the node of its routes, and lines refine it for the routes of a
// line, such as a Flask decorator or an Express router declared in the same file.
type fileMounts struct {
	def   node
	lines []lineNode
}

type lineNode struct {
	line int
	node node
}

// Scan reads the project at dir and builds its Table. It never writes to dir; a file that cannot be read is
// skipped.
func Scan(ctx context.Context, dir string) (*Table, error) {
	src, err := load(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("mount: %w", err)
	}
	t := &Table{files: map[string]*fileMounts{}, g: newGraph()}
	scanDjango(src, t)
	scanFlask(src, t)
	scanExpress(src, t)
	scanSpring(src, t)
	return t, nil
}

// Prefixes returns the prefixes of the route declared at line of file, the file relative to the project root
// with "/". It returns nil when the file is not mounted under any prefix. An empty prefix in the result means
// the route is also reachable as it is written.
func (t *Table) Prefixes(file string, line int) []string {
	fm, ok := t.files[file]
	if !ok {
		return nil
	}
	n := fm.def
	for _, ln := range fm.lines {
		if ln.line <= line {
			n = ln.node
		}
	}
	got := t.g.prefixes(n)
	for _, p := range got {
		if p != "" {
			return got
		}
	}
	return nil
}

// Join writes uri under prefix the way the frameworks do: one "/" between them and a leading "/". The trailing
// "/" of uri is kept; an empty uri is the root of the prefix, "/prefix/".
func Join(prefix, uri string) string {
	p := strings.Trim(prefix, "/")
	if p == "" {
		return uri
	}
	return "/" + p + "/" + strings.TrimLeft(uri, "/")
}

// HasPrefix reports whether uri already starts with prefix, segment by segment.
func HasPrefix(uri, prefix string) bool {
	u, p := strings.Trim(uri, "/"), strings.Trim(prefix, "/")
	return p == "" || u == p || strings.HasPrefix(u, p+"/")
}

// file returns the mounts of rel, creating them with its own file node as default.
func (t *Table) file(rel string) *fileMounts {
	fm, ok := t.files[rel]
	if !ok {
		fm = &fileMounts{def: fileNode(rel)}
		t.files[rel] = fm
	}
	return fm
}

// addLine records that the route at line of rel belongs to n.
func (t *Table) addLine(rel string, line int, n node) {
	fm := t.file(rel)
	fm.lines = append(fm.lines, lineNode{line: line, node: n})
	sort.SliceStable(fm.lines, func(i, j int) bool { return fm.lines[i].line < fm.lines[j].line })
}

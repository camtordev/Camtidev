package schemacheck

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
)

// maxDepth is how many imports are followed from a page to the file with its schema.
const maxDepth = 6

// imports matches the import of a file and what it takes from it.
var imports = regexp.MustCompile(`(?:import|export)\s+(?:type\s+)?([\w*{}\s,$]*?)\s*(?:from\s*)?['"]([^'"\n]+)['"]|` +
	`()import\(\s*['"]([^'"\n]+)['"]\s*\)`)

// word matches the names of an import.
var word = regexp.MustCompile(`[\w$]+`)

// graph is which files of the application each one imports.
type graph struct {
	files map[string]*codefile.File
	order []string
}

// edge is an import: the file and the names that are taken from it.
type edge struct {
	file  string
	names []string
}

func newGraph(files []*codefile.File) *graph {
	g := &graph{files: map[string]*codefile.File{}}
	for _, f := range files {
		g.files[f.Rel] = f
		g.order = append(g.order, f.Rel)
	}
	return g
}

// edges returns the files of the application that a file imports.
func (g *graph) edges(rel string) []edge {
	var out []edge
	for _, m := range imports.FindAllStringSubmatch(string(g.files[rel].Src), -1) {
		if to := g.resolve(rel, m[2]+m[4]); to != "" {
			out = append(out, edge{to, slices.DeleteFunc(word.FindAllString(m[1], -1),
				func(w string) bool { return w == "as" || w == "default" || w == "type" })})
		}
	}
	return out
}

// resolve returns the file that an import names: by its place or, from the root of the code, with an alias as "@/".
func (g *graph) resolve(from, spec string) string {
	var bases []string
	switch {
	case strings.HasPrefix(spec, "."):
		bases = []string{path.Join(path.Dir(from), spec)}
	case strings.HasPrefix(spec, "@/"), strings.HasPrefix(spec, "~/"):
		for d := path.Dir(from); ; d = path.Dir(d) {
			bases = append(bases, path.Join(d, spec[2:]))
			if d == "." || d == "/" {
				break
			}
		}
	default:
		return ""
	}
	for _, b := range bases {
		for _, ext := range append([]string{""}, scripts...) {
			if _, ok := g.files[b+ext]; ok {
				return b + ext
			}
		}
		for _, ext := range scripts {
			if _, ok := g.files[b+"/index"+ext]; ok {
				return b + "/index" + ext
			}
		}
	}
	return ""
}

// reach returns the files that a page uses. Of a file that only gives others, as an index, only the ones with the names
// that are asked for are followed: else each page would use every form of the application.
func (g *graph) reach(page string) []string {
	if g.files[page] == nil {
		return nil
	}
	seen := map[string]bool{page: true}
	out := []string{page}
	level := g.edges(page)
	for depth := 0; depth < maxDepth && len(level) > 0; depth++ {
		var next []edge
		for _, e := range level {
			if isIndex(e.file) {
				next = append(next, g.given(e)...)
				continue
			}
			if !seen[e.file] {
				seen[e.file] = true
				out = append(out, e.file)
				next = append(next, g.edges(e.file)...)
			}
		}
		level = next
	}
	return out
}

func isIndex(rel string) bool {
	return strings.TrimSuffix(path.Base(rel), path.Ext(rel)) == "index"
}

// given returns the files behind an index that have one of the names of an import.
func (g *graph) given(e edge) []edge {
	var out []edge
	for _, to := range g.edges(e.file) {
		base := strings.TrimSuffix(path.Base(to.file), path.Ext(to.file))
		if slices.ContainsFunc(e.names, func(n string) bool {
			return n == base || slices.Contains(to.names, n) ||
				regexp.MustCompile(`\bexport\b[^\n]*\b`+regexp.QuoteMeta(n)+`\b`).Match(g.files[to.file].Src)
		}) {
			out = append(out, edge{to.file, e.names})
		}
	}
	return out
}

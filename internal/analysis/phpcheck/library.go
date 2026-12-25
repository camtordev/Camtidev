package phpcheck

import (
	"path"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis/codefile"
)

// maxIncludes bounds how many files are followed, one inside the other, to find a function.
const maxIncludes = 4

// function is one that a project declares, with the file where it is.
type function struct {
	file *codefile.File
	node *ts.Node
}

// library is what the files of a project give to each other.
type library struct {
	// functions are the ones of each file, by the name of the file and theirs in lower case; one declared twice in a
	// file has two.
	functions map[string]map[string][]function
	// includes are the files that each one includes, as it writes them.
	includes map[string][]string
	// declared are the names of all the functions, and reached the files found for each page.
	declared map[string]bool
	reached  map[string][]string
}

func newLibrary() *library {
	return &library{functions: map[string]map[string][]function{}, includes: map[string][]string{},
		declared: map[string]bool{}, reached: map[string][]string{}}
}

// add notes the functions of a file and the files that it includes.
func (l *library) add(f *codefile.File, root *ts.Node) {
	own := map[string][]function{}
	walk(root, func(n *ts.Node) {
		switch n.Kind() {
		case "function_definition":
			name := strings.ToLower(n.ChildByFieldName("name").Utf8Text(f.Src))
			own[name], l.declared[name] = append(own[name], function{f, n}), true
		case "include_expression", "include_once_expression", "require_expression", "require_once_expression":
			last := ""
			walk(n, func(c *ts.Node) {
				if text := literal(c.Utf8Text(f.Src)); strings.HasSuffix(text, ".php") &&
					(c.Kind() == "string" || c.Kind() == "encapsed_string") {
					last = text
				}
			})
			if last != "" {
				l.includes[f.Rel] = append(l.includes[f.Rel], last)
			}
		}
	})
	l.functions[f.Rel] = own
}

// find returns the function that a page calls: the only one with the name in the page and in the files that it
// includes.
func (l *library) find(page, name string) (function, bool) {
	var found []function
	if l.declared[name] {
		for _, rel := range l.reach(page) {
			found = append(found, l.functions[rel][name]...)
		}
	}
	if len(found) != 1 {
		return function{}, false
	}
	return found[0], true
}

// reach returns a page and the files that it includes, also through others.
func (l *library) reach(page string) []string {
	if files, ok := l.reached[page]; ok {
		return files
	}
	files := []string{page}
	for from, level := 0, 0; from < len(files) && level < maxIncludes; level++ {
		to := len(files)
		for _, rel := range files[from:to] {
			for _, spec := range l.includes[rel] {
				if other := l.resolve(rel, page, spec); other != "" && !slices.Contains(files, other) {
					files = append(files, other)
				}
			}
		}
		from = to
	}
	l.reached[page] = files
	return files
}

// resolve returns the file that an include means: beside the file, beside the page that the server runs, or the only
// one of the project whose address ends like it.
func (l *library) resolve(from, page, spec string) string {
	spec = strings.TrimLeft(spec, "/")
	for _, base := range []string{from, page} {
		if at := path.Join(path.Dir(base), spec); l.functions[at] != nil {
			return at
		}
	}
	end, found := "/"+strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(spec, "../", "")), "/"), ""
	for rel := range l.functions {
		if strings.HasSuffix("/"+rel, end) {
			if found != "" {
				return ""
			}
			found = rel
		}
	}
	return found
}

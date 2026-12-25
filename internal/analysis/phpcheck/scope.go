package phpcheck

import (
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis/codefile"
)

// scope is the code of a function, whose variables are not the ones of the page with the same name.
type scope struct {
	start, end uint
	// shared are the variables that it takes from outside: the ones that it calls global or uses.
	shared []string
}

// variable is a variable of a function, or of the page when from is 0.
type variable struct {
	from uint
	name string
}

// scopesOf returns the functions of a page, each one before the ones inside it.
func scopesOf(f *codefile.File, root *ts.Node) []scope {
	var out []scope
	walk(root, func(n *ts.Node) {
		switch n.Kind() {
		case "function_definition", "method_declaration", "anonymous_function",
			"anonymous_function_creation_expression":
			out = append(out, scope{start: n.StartByte(), end: n.EndByte()})
		case "global_declaration", "anonymous_function_use_clause":
			i := inner(out, n.StartByte())
			if i < 0 {
				return
			}
			walk(n, func(v *ts.Node) {
				if v.Kind() == "variable_name" {
					out[i].shared = append(out[i].shared, v.Utf8Text(f.Src))
				}
			})
		}
	})
	return out
}

// inner returns the position of the innermost scope around a place, or -1.
func inner(scopes []scope, at uint) int {
	for i := len(scopes) - 1; i >= 0; i-- {
		if scopes[i].start <= at && at < scopes[i].end {
			return i
		}
	}
	return -1
}

// variable returns which one a name is where n uses it.
func (p *page) variable(n *ts.Node) variable {
	name, scopes := p.text(n), p.scopes
	for i := inner(scopes, n.StartByte()); i >= 0; i = inner(scopes[:i], n.StartByte()) {
		if !slices.Contains(scopes[i].shared, name) {
			return variable{from: scopes[i].start, name: name}
		}
	}
	return variable{name: name}
}

package mount

import (
	"regexp"
	"strings"
)

var (
	expressUse   = regexp.MustCompile(`\.use\(`)
	expressRoute = regexp.MustCompile(`\b(\w+)\.(?:get|post|put|patch|delete|all|options|head|route)\(\s*['"` + "`]")
	jsDeclared   = regexp.MustCompile(`\b(?:const|let|var)\s+(\w+)\s*=`)
	jsMember     = regexp.MustCompile(`^(\w+)(?:\.\w+)*(?:\(\))?$`)
	jsAssigned   = regexp.MustCompile(`(\w+)\s*=\s*$`)
)

// express is one JavaScript or TypeScript file read for its mounts.
type express struct {
	f        *srcFile
	imports  map[string]string
	declared map[string]bool
	// local are the routers declared in the file and mounted in it, each a node of its own.
	local map[string]bool
}

// scanExpress mounts what each app.use() or router.use() of a file gives a path to: a file required inline, an
// imported router or a router declared in the same file; routers of a file without a path are mounted at the
// prefix of their parent. The routes of a router declared and mounted in the same file are lines of its node.
func scanExpress(src *source, t *Table) {
	for _, f := range src.byLang(langJS) {
		if !strings.Contains(f.text, ".use(") {
			continue
		}
		ex, uses := newExpress(src, f)
		for _, u := range uses {
			parent := ex.node(u.receiver)
			for _, a := range u.args {
				child, file := ex.target(a)
				if file != "" {
					t.file(file)
				}
				if child != "" {
					t.g.mount(child, parent, u.path)
				}
			}
		}
		ex.routes(t)
	}
}

// newExpress reads the imports, the variables and the .use() calls of f; a variable declared in f and given to
// one of its .use() calls is a router of its own.
func newExpress(src *source, f *srcFile) (*express, []use) {
	ex := &express{f: f, imports: src.jsImports(f), declared: map[string]bool{}, local: map[string]bool{}}
	for _, m := range jsDeclared.FindAllStringSubmatch(f.text, -1) {
		if _, imported := ex.imports[m[1]]; !imported {
			ex.declared[m[1]] = true
		}
	}
	uses := ex.uses(src)
	for _, u := range uses {
		for _, a := range u.args {
			ex.local[a] = ex.local[a] || ex.declared[a]
		}
	}
	return ex, uses
}

// use is one .use() call: the receiver, the path ("" when it has none) and the arguments after the path.
type use struct {
	receiver string
	path     string
	args     []string
}

func (ex *express) uses(src *source) []use {
	text := ex.f.text
	var out []use
	for _, m := range expressUse.FindAllStringIndex(text, -1) {
		args, _, ok := callArgs(text, m[1]-1)
		parts := splitArgs(args)
		if !ok || len(parts) == 0 {
			continue
		}
		u := use{receiver: receiverOf(text, m[0])}
		if p, isPath := stringValue(parts[0]); isPath {
			u.path, parts = p, parts[1:]
		}
		for _, a := range parts {
			if req := jsRequireCall.FindStringSubmatch(a); req != nil {
				if target := src.jsModule(ex.f.rel, req[1]); target != "" {
					u.args = append(u.args, "\x00"+target)
				}
				continue
			}
			if mm := jsMember.FindStringSubmatch(a); mm != nil {
				u.args = append(u.args, mm[1])
			}
		}
		out = append(out, u)
	}
	return out
}

// target returns the node an argument of .use() mounts, with its file when it is one: a required or imported
// file, or a router of the file.
func (ex *express) target(arg string) (n node, file string) {
	if file, ok := strings.CutPrefix(arg, "\x00"); ok {
		return fileNode(file), file
	}
	if file, ok := ex.imports[arg]; ok {
		return fileNode(file), file
	}
	if ex.local[arg] {
		return varNode(ex.f.rel, arg), ""
	}
	return "", ""
}

// node is the node of a receiver: its own for a router declared and mounted in the file, the file otherwise.
func (ex *express) node(receiver string) node {
	if ex.local[receiver] {
		return varNode(ex.f.rel, receiver)
	}
	return fileNode(ex.f.rel)
}

// routes records the routes of the routers declared and mounted in the file as lines of their nodes; every
// other route is a line of the file.
func (ex *express) routes(t *Table) {
	for _, m := range expressRoute.FindAllStringSubmatchIndex(ex.f.text, -1) {
		t.addLine(ex.f.rel, ex.f.line(m[0]), ex.node(ex.f.text[m[2]:m[3]]))
	}
}

// receiverOf returns the name of what .use() at dot is called on: the identifier before it (router.use), or the
// variable a chained call is assigned to (const api = Router().use(...)). It returns "" for an unnamed receiver,
// such as export default Router().use(...). A chain goes on across lines only when the next line starts with ".".
func receiverOf(text string, dot int) string {
	i := dot - 1
	for i >= 0 {
		c := text[i]
		switch {
		case c == ')':
			i = openParen(text, i) - 1
		case c == '\n' && !strings.HasPrefix(strings.TrimLeft(text[i+1:dot+1], " \t\r"), "."):
			return assigned(text[:i+1], text[i+1:dot])
		case isIdent(c) || c == '.' || c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i--
		default:
			return assigned(text[:i+1], text[i+1:dot])
		}
	}
	return assigned("", text[:dot])
}

// assigned returns the receiver of a chain expr preceded by before: the variable it is assigned to when it is a
// chained call, or its last identifier when it is a plain name.
func assigned(before, expr string) string {
	expr = strings.TrimSpace(expr)
	if !strings.Contains(expr, "(") {
		fields := strings.FieldsFunc(expr, func(r rune) bool { return r > 127 || !isIdent(byte(r)) })
		if len(fields) == 0 {
			return ""
		}
		return fields[len(fields)-1]
	}
	if m := jsAssigned.FindStringSubmatch(before); m != nil {
		return m[1]
	}
	return ""
}

// openParen returns the index of the "(" that matches the ")" at close, or -1.
func openParen(text string, closing int) int {
	depth := 0
	for i := closing; i >= 0; i-- {
		switch text[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isIdent(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

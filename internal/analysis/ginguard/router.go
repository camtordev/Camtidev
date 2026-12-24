package ginguard

import (
	"go/ast"
	"go/types"
	"path"
	"slices"
	"strings"
)

var anyMethod = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

// groupMethod returns the group and the method of an expression such as v1.Use, also when a struct embeds the engine.
func (it *interp) groupMethod(fr *frame, fun ast.Expr) (*group, string) {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return nil, ""
	}
	if _, isImport := it.importOf(fr, sel.X); isImport {
		return nil, ""
	}
	switch x := it.eval(fr, sel.X).(type) {
	case *group:
		return x, sel.Sel.Name
	case *object:
		if _, own := x.decl.src.pkg.funcs[x.name+"."+sel.Sel.Name]; own {
			return nil, ""
		}
		for _, f := range x.decl.typ.Fields.List {
			if g, ok := it.embeddedGroup(x, f); ok {
				return g, sel.Sel.Name
			}
		}
	}
	return nil, ""
}

func (it *interp) embeddedGroup(o *object, f *ast.Field) (*group, bool) {
	if len(f.Names) > 0 {
		return nil, false
	}
	g, ok := it.embedded(o, f).(*group)
	return g, ok
}

// groupCall follows a call to a method of an engine or a group.
func (it *interp) groupCall(fr *frame, g *group, name string, e *ast.CallExpr) value {
	switch name {
	case "Group":
		if len(e.Args) == 0 {
			return nil
		}
		uri, known := text(it.eval(fr, e.Args[0]))
		sub := &group{prefix: join(g.prefix, uri), known: g.known && known, branch: it.branch}
		sub.guards = append(slices.Clone(g.guards), it.guardsOf(fr, e.Args[1:])...)
		return sub
	case "Use":
		// Under a condition the middleware may not be there, unless the group is made in the same place
		if g.branch == it.branch {
			g.guards = append(slices.Clone(g.guards), it.guardsOf(fr, e.Args)...)
		}
		return g
	case "GET", "POST", "PUT", "PATCH", "DELETE":
		it.register(fr, g, []string{name}, e.Args, e)
		return g
	case "Any":
		it.register(fr, g, anyMethod, e.Args, e)
		return g
	case "Handle", "Match":
		if len(e.Args) > 0 {
			it.register(fr, g, methods(it.eval(fr, e.Args[0])), e.Args[1:], e)
		}
		return g
	case "HEAD", "OPTIONS", "Static", "StaticFile", "StaticFS", "StaticFileFS":
		return g
	}
	for _, a := range e.Args {
		it.eval(fr, a)
	}
	return nil
}

// methods are the HTTP methods of the first argument of Handle and Match. The constants of net/http are known by name.
func methods(v value) []string {
	one := func(v value) string {
		if x, ok := v.(external); ok {
			if name, ok := strings.CutPrefix(x.hint, "net/http Method"); ok {
				return strings.ToUpper(name)
			}
		}
		s, _ := text(v)
		return s
	}
	many, ok := v.(list)
	if !ok {
		many = list{v}
	}
	var out []string
	for _, m := range many {
		if s := one(m); slices.Contains(anyMethod, s) {
			out = append(out, s)
		}
	}
	return out
}

// register records a route: its path, its own middleware and, at the end, its handler.
func (it *interp) register(fr *frame, g *group, methods []string, args []ast.Expr, e *ast.CallExpr) {
	if len(args) < 2 {
		return
	}
	uri, known := text(it.eval(fr, args[0]))
	if !g.known || !known {
		return
	}
	guards := append(slices.Clone(g.guards), it.guardsOf(fr, args[1:len(args)-1])...)
	for _, m := range methods {
		it.routes = append(it.routes,
			route{method: m, uri: join(g.prefix, uri), guards: guards, at: it.at(fr, e.Args[0])})
	}
}

// guardsOf returns the middleware of a list that ask for a session or a permission.
func (it *interp) guardsOf(fr *frame, args []ast.Expr) []guard {
	var out []guard
	for _, a := range args {
		v := it.eval(fr, a)
		many, ok := v.(list)
		if !ok {
			many = list{v}
		}
		for _, m := range many {
			if m == nil {
				m = external{label: types.ExprString(a), hint: types.ExprString(a)}
			}
			if name, ok := it.guards(m); ok {
				out = append(out, guard{name: strings.ReplaceAll(name, ",", "|"), at: it.at(fr, a)})
			}
		}
	}
	return out
}

func (it *interp) at(fr *frame, n ast.Node) place {
	return place{file: fr.src.file, line: it.prog.fset.Position(n.Pos()).Line}
}

// join writes a path under a prefix as Gin does, which keeps the final slash of the path.
func join(prefix, uri string) string {
	if uri == "" {
		return prefix
	}
	out := path.Join(prefix, uri)
	if strings.HasSuffix(uri, "/") && !strings.HasSuffix(out, "/") {
		out += "/"
	}
	return out
}

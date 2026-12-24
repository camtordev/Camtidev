package ginguard

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

// closure is the function as a value; recv is the object of a method.
func (f *function) closure(recv value) *closure {
	label := f.src.pkg.name + "." + f.decl.Name.Name
	return &closure{typ: f.decl.Type, body: f.decl.Body, src: f.src, id: f, recv: recv, fn: f, label: label}
}

func (it *interp) callExpr(fr *frame, e *ast.CallExpr) value {
	fun := ast.Unparen(e.Fun)
	if g, name := it.groupMethod(fr, fun); g != nil {
		return it.groupCall(fr, g, name, e)
	}
	f := it.eval(fr, fun)
	args := make([]value, 0, len(e.Args))
	for _, a := range e.Args {
		args = append(args, it.eval(fr, a))
	}
	if len(args) == 1 {
		if t, ok := args[0].(tuple); ok {
			args = t
		}
	}
	switch f := f.(type) {
	case *closure:
		return it.call(f, args)
	case external:
		return it.library(f, e, args)
	}
	if id, ok := fun.(*ast.Ident); ok {
		return it.builtin(fr, id.Name, e, args)
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok && hasGroup(args) {
		// Through an interface: the only method with the name is the one
		if named := it.prog.methods[sel.Sel.Name]; len(named) == 1 {
			return it.call(named[0].closure(it.receiver(named[0])), args)
		}
	}
	for _, a := range args {
		it.callback(a)
	}
	return nil
}

func hasGroup(args []value) bool {
	for _, a := range args {
		if _, ok := a.(*group); ok {
			return true
		}
	}
	return false
}

func (it *interp) receiver(f *function) value {
	return it.zero(f.decl.Recv.List[0].Type, f.src)
}

// library is the result of a call to a library. A conversion to gin.HandlerFunc gives the function itself.
func (it *interp) library(f external, e *ast.CallExpr, args []value) value {
	path, name, _ := strings.Cut(f.hint, " ")
	if path == ginPath {
		switch name {
		case "New", "Default":
			return &group{prefix: "/", known: true, branch: it.branch}
		case "HandlerFunc":
			if len(args) == 1 {
				return args[0]
			}
		}
	}
	for _, a := range args {
		it.callback(a)
	}
	return external{label: types.ExprString(e.Fun), hint: f.hint}
}

func (it *interp) builtin(fr *frame, name string, e *ast.CallExpr, args []value) value {
	switch {
	case name == "append" && len(args) > 0:
		out, ok := args[0].(list)
		if !ok && args[0] != nil {
			return nil
		}
		out = append(list{}, out...)
		for i, a := range args[1:] {
			if more, ok := a.(list); ok && e.Ellipsis.IsValid() && i == len(args)-2 {
				out = append(out, more...)
				continue
			}
			out = append(out, a)
		}
		return out
	case name == "new" && len(e.Args) == 1:
		return it.zero(e.Args[0], fr.src)
	}
	return nil
}

// callback follows a function literal that somebody else will call, once.
func (it *interp) callback(v value) {
	if c, ok := v.(*closure); ok && c.fn == nil && !it.done[c.id] {
		it.call(c, nil)
	}
}

// call follows a function with some arguments and returns its result. A function that calls itself is not followed
// again.
func (it *interp) call(c *closure, args []value) value {
	if it.running[c.id] || it.depth >= maxDepth || it.steps > maxSteps {
		return nil
	}
	it.running[c.id], it.done[c.id] = true, true
	it.depth++
	defer func() {
		delete(it.running, c.id)
		it.depth--
	}()
	fr := &frame{src: c.src, vars: it.bind(c, args), branch: it.branch}
	it.block(fr, c.body.List)
	for i, r := range fr.results {
		fr.results[i] = named(c, r, args)
	}
	switch len(fr.results) {
	case 0:
		return nil
	case 1:
		return fr.results[0]
	}
	return tuple(fr.results)
}

// bind returns the variables that a function starts with. An argument that nobody knows still has its type.
func (it *interp) bind(c *closure, args []value) *scope {
	vars := newScope(c.outer)
	if c.fn != nil && c.fn.decl.Recv != nil {
		for _, n := range c.fn.decl.Recv.List[0].Names {
			vars.vars[n.Name] = c.recv
		}
	}
	i := 0
	for _, p := range c.typ.Params.List {
		_, variadic := p.Type.(*ast.Ellipsis)
		for _, n := range p.Names {
			v := argument(args, i, variadic)
			if v == nil {
				v = it.zero(p.Type, c.src)
			}
			vars.vars[n.Name] = v
			i++
		}
		if len(p.Names) == 0 {
			i++
		}
	}
	return vars
}

// argument is the value of the i-th parameter; a variadic one takes the rest.
func argument(args []value, i int, variadic bool) value {
	if i >= len(args) {
		return nil
	}
	if _, isList := args[i].(list); !variadic || isList && len(args) == i+1 {
		return args[i]
	}
	return append(list{}, args[i:]...)
}

// named gives a middleware the name of the function that makes it, with the texts it asks for: "auth.Role:admin".
func named(c *closure, result value, args []value) value {
	if c.label == "" {
		return result
	}
	label := c.label
	var texts []string
	for _, a := range args {
		if v, ok := a.(constant.Value); ok && v.Kind() == constant.String {
			texts = append(texts, constant.StringVal(v))
		}
	}
	if len(texts) > 0 {
		label += ":" + strings.Join(texts, "|")
	}
	switch r := result.(type) {
	case *closure:
		if r.fn == nil && r.label == "" {
			made := *r
			made.label = label
			return &made
		}
	case external:
		return external{label: label, hint: r.hint + " " + c.label}
	}
	return result
}

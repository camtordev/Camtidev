package ginguard

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

// eval returns the value of an expression and follows the calls in it.
func (it *interp) eval(fr *frame, e ast.Expr) value {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return it.eval(fr, e.X)
	case *ast.StarExpr:
		return it.eval(fr, e.X)
	case *ast.TypeAssertExpr:
		return it.eval(fr, e.X)
	case *ast.BasicLit:
		return constant.MakeFromLiteral(e.Value, e.Kind, 0)
	case *ast.Ident:
		return it.ident(fr, e.Name)
	case *ast.UnaryExpr:
		return it.unary(fr, e)
	case *ast.BinaryExpr:
		return binary(it.eval(fr, e.X), it.eval(fr, e.Y), e.Op)
	case *ast.SelectorExpr:
		return it.selector(fr, e)
	case *ast.CompositeLit:
		return it.composite(fr, e)
	case *ast.FuncLit:
		return &closure{typ: e.Type, body: e.Body, src: fr.src, id: e, outer: fr.vars}
	case *ast.CallExpr:
		return it.callExpr(fr, e)
	}
	return nil
}

func (it *interp) ident(fr *frame, name string) value {
	if v, ok := fr.vars.lookup(name); ok {
		return v
	}
	if v := it.global(fr.src.pkg, name); v != nil {
		return v
	}
	if name == "true" || name == "false" {
		return constant.MakeBool(name == "true")
	}
	return nil
}

// global is the value of a name of a package: a function, a constant or a variable, evaluated once.
func (it *interp) global(k *pkg, name string) value {
	if v, ok := k.globals[name]; ok {
		return v
	}
	if f, ok := k.funcs[name]; ok {
		return f.closure(nil)
	}
	d, ok := k.vars[name]
	if !ok {
		return nil
	}
	k.globals[name] = nil // a variable that depends on itself is unknown
	v := it.eval(&frame{src: d.src, vars: newScope(nil), branch: it.branch}, d.expr)
	k.globals[name] = v
	return v
}

func (it *interp) unary(fr *frame, e *ast.UnaryExpr) value {
	v := it.eval(fr, e.X)
	switch e.Op {
	case token.AND:
		return v
	case token.NOT:
		if is, known := truth(v); known {
			return constant.MakeBool(!is)
		}
	}
	return nil
}

// binary joins two constants; "and" and "or" also decide with only one of them.
func binary(a, b value, op token.Token) value {
	if op == token.LAND || op == token.LOR {
		x, knownX := truth(a)
		y, knownY := truth(b)
		decides := op == token.LOR // the value that settles the result by itself
		switch {
		case knownX && x == decides, knownY && y == decides:
			return constant.MakeBool(decides)
		case knownX && knownY:
			return constant.MakeBool(!decides)
		}
		return nil
	}
	x, ok1 := a.(constant.Value)
	y, ok2 := b.(constant.Value)
	if !ok1 || !ok2 || x.Kind() != y.Kind() {
		return nil
	}
	switch op {
	case token.EQL, token.NEQ:
		return constant.MakeBool(constant.Compare(x, op, y))
	case token.ADD:
		if x.Kind() == constant.String {
			return constant.BinaryOp(x, op, y)
		}
	}
	return nil
}

func (it *interp) selector(fr *frame, e *ast.SelectorExpr) value {
	if target, ok := it.importOf(fr, e.X); ok {
		if k := it.prog.imported(target); k != nil {
			return it.global(k, e.Sel.Name)
		}
		return external{label: types.ExprString(e), hint: target + " " + e.Sel.Name}
	}
	switch x := it.eval(fr, e.X).(type) {
	case *object:
		return it.member(x, e.Sel.Name)
	case external:
		return external{label: types.ExprString(e), hint: x.hint + " " + types.ExprString(e)}
	case nil:
		return it.onlyMiddleware(e.Sel.Name)
	}
	return nil
}

// onlyMiddleware is the method of an unknown object, such as an interface, when only one of the project has the name
// and it is a middleware or makes one.
func (it *interp) onlyMiddleware(name string) value {
	named := it.prog.methods[name]
	if len(named) != 1 {
		return nil
	}
	f := named[0]
	typ := f.decl.Type
	makes := typ.Results != nil && len(typ.Results.List) == 1 &&
		types.ExprString(typ.Results.List[0].Type) == "gin.HandlerFunc"
	is := len(typ.Params.List) == 1 && types.ExprString(typ.Params.List[0].Type) == "*gin.Context"
	if !makes && !is {
		return nil
	}
	return f.closure(it.receiver(f))
}

// importOf returns the import path that a name stands for in a file, unless a variable hides it.
func (it *interp) importOf(fr *frame, x ast.Expr) (string, bool) {
	id, ok := x.(*ast.Ident)
	if !ok {
		return "", false
	}
	if _, hidden := fr.vars.lookup(id.Name); hidden {
		return "", false
	}
	if target, ok := fr.src.imports[id.Name]; ok {
		return target, true
	}
	for name, target := range fr.src.imports { // a package whose name is not the last part of its path
		if k := it.prog.imported(target); k != nil && k.name == id.Name && name == importName(target) {
			return target, true
		}
	}
	return "", false
}

// member is a field or a method of an object, also of the structs embedded in it.
func (it *interp) member(o *object, name string) value {
	if v, ok := o.fields[name]; ok {
		return v
	}
	if f, ok := o.decl.src.pkg.funcs[o.name+"."+name]; ok {
		return f.closure(o)
	}
	for _, field := range o.decl.typ.Fields.List {
		for _, n := range field.Names {
			if n.Name == name {
				v := it.zero(field.Type, o.decl.src)
				o.fields[name] = v
				return v
			}
		}
	}
	for _, field := range o.decl.typ.Fields.List {
		if len(field.Names) > 0 {
			continue
		}
		if inner, ok := it.embedded(o, field).(*object); ok {
			if v := it.member(inner, name); v != nil {
				return v
			}
		}
	}
	return nil
}

// embedded is the value of a field without a name.
func (it *interp) embedded(o *object, field *ast.Field) value {
	name := typeName(field.Type)
	if sel, ok := strip(field.Type).(*ast.SelectorExpr); ok {
		name = sel.Sel.Name
	}
	v, ok := o.fields[name]
	if !ok && name != o.name {
		v = it.zero(field.Type, o.decl.src)
		o.fields[name] = v
	}
	return v
}

// composite is a literal of a struct of the project, or of a list.
func (it *interp) composite(fr *frame, e *ast.CompositeLit) value {
	if _, ok := e.Type.(*ast.ArrayType); ok {
		out := list{}
		for _, x := range e.Elts {
			out = append(out, it.eval(fr, x))
		}
		return out
	}
	var o *object
	if e.Type != nil {
		o, _ = it.zero(e.Type, fr.src).(*object)
	}
	for i, x := range e.Elts {
		name := ""
		if kv, ok := x.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				name = id.Name
			}
			x = kv.Value
		}
		v := it.eval(fr, x)
		if o == nil {
			it.callback(v) // a function that a library will call, such as the one of a command
			continue
		}
		if name == "" {
			name = o.fieldAt(i)
		}
		o.fields[name] = v
	}
	if o == nil {
		return nil
	}
	return o
}

// fieldAt is the name of the i-th field.
func (o *object) fieldAt(i int) string {
	for _, f := range o.decl.typ.Fields.List {
		for _, n := range f.Names {
			if i == 0 {
				return n.Name
			}
			i--
		}
		if len(f.Names) == 0 {
			if i == 0 {
				return typeName(f.Type)
			}
			i--
		}
	}
	return ""
}

package ginguard

import (
	"go/ast"
	"go/constant"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

var (
	// accessName tells, by its name, a middleware of a library, whose code is not in the project.
	accessName = regexp.MustCompile(`(?i)auth($|[^o]|ori[sz])|jwt|login|permission|role|casbin`)
	// otherName are the ones that stop a request for another reason than who makes it.
	otherName = regexp.MustCompile(`(?i)csrf|xsrf|cors|rate_?limit|throttle|optional`)
	loginPath = regexp.MustCompile(`(?i)log-?_?in|sign-?_?in|auth`)
)

// guards reports whether a middleware decides who enters, and its name. The code of the project says it: it stops the
// request (Abort) and answers that the visitor has no session or permission (401, 403 or the login page). One that only
// reads the user when there is one lets everybody in, so it is not a guard.
func (it *interp) guards(m value) (string, bool) {
	switch m := m.(type) {
	case external:
		return m.label, accessName.MatchString(m.hint) && !otherName.MatchString(m.hint)
	case *closure:
		label := m.label
		if label == "" {
			label = m.src.pkg.name + ".func"
		}
		if otherName.MatchString(strings.SplitN(label, ":", 2)[0]) {
			return label, false
		}
		c := &check{it: it, reading: map[any]bool{}}
		c.function(m, m.outer, true)
		return label, c.aborts && c.denies && !c.optional
	}
	return "", false
}

// check reads the body of a middleware.
type check struct {
	it *interp
	// reading are the functions being read, so that one that calls itself ends.
	reading map[any]bool
	// aborts, denies: it stops the request, it answers 401, 403 or the login page.
	aborts, denies bool
	// optional: it lets the request go on when there are no credentials.
	optional bool
}

// body is the function being read: known are the values it was made with, without the names it declares again.
type body struct {
	fr  *frame
	top bool
}

func (c *check) function(f *closure, known *scope, top bool) {
	if c.it.steps++; c.reading[f.id] || c.it.steps > maxSteps {
		return
	}
	c.reading[f.id] = true
	defer delete(c.reading, f.id)
	vars := newScope(known)
	if f.fn != nil && f.fn.decl.Recv != nil {
		for _, n := range f.fn.decl.Recv.List[0].Names {
			vars.vars[n.Name] = f.recv
		}
	}
	hide := func(n ast.Expr) {
		if id, ok := n.(*ast.Ident); ok {
			vars.vars[id.Name] = nil
		}
	}
	if top {
		for _, p := range f.typ.Params.List {
			for _, n := range p.Names {
				hide(n)
			}
		}
	}
	ast.Inspect(f.body, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok {
			for _, l := range a.Lhs {
				hide(l)
			}
		}
		return true
	})
	c.block(body{fr: &frame{src: f.src, vars: vars}, top: top}, f.body.List)
}

// block reads statements in order and reports whether they always leave the function.
func (c *check) block(b body, stmts []ast.Stmt) bool {
	for _, s := range stmts {
		if c.stmt(b, s) {
			return true
		}
	}
	return false
}

func (c *check) stmt(b body, s ast.Stmt) bool {
	switch s := s.(type) {
	case nil:
		return false
	case *ast.ReturnStmt:
		c.look(b, s)
		return true
	case *ast.BlockStmt:
		return c.block(b, s.List)
	case *ast.IfStmt:
		return c.condition(b, s)
	case *ast.ForStmt:
		c.block(b, s.Body.List)
	case *ast.RangeStmt:
		c.block(b, s.Body.List)
	case *ast.SwitchStmt:
		c.block(b, s.Body.List)
	case *ast.TypeSwitchStmt:
		c.block(b, s.Body.List)
	case *ast.CaseClause:
		c.block(b, s.Body)
	default:
		c.look(b, s)
	}
	return false
}

func (c *check) condition(b body, s *ast.IfStmt) bool {
	c.stmt(b, s.Init)
	c.look(b, s.Cond)
	if is, known := truth(c.fold(b, s.Cond)); known {
		if is {
			return c.block(b, s.Body.List)
		}
		return c.stmt(b, s.Else)
	}
	then := &check{it: c.it, reading: c.reading}
	leaves := then.block(b, s.Body.List)
	if b.top && leaves && !then.aborts && !then.denies && missing(s.Cond) {
		c.optional = true
	}
	c.aborts, c.denies = c.aborts || then.aborts, c.denies || then.denies
	c.optional = c.optional || then.optional
	other := c.stmt(b, s.Else)
	return leaves && other
}

// missing reports whether a condition holds when the request has no credentials: x == "", len(x) == 0, x == nil,
// err != nil or !ok.
func missing(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.UnaryExpr:
		id, ok := e.X.(*ast.Ident)
		return e.Op == token.NOT && ok && (id.Name == "ok" || id.Name == "exists" || id.Name == "found")
	case *ast.BinaryExpr:
		if e.Op == token.LOR {
			return missing(e.X) || missing(e.Y)
		}
		return isEmpty(e)
	}
	return false
}

// isEmpty reports whether a comparison finds nothing, or an error.
func isEmpty(e *ast.BinaryExpr) bool {
	switch y := e.Y.(type) {
	case *ast.BasicLit:
		return e.Op == token.EQL && slices.Contains([]string{`""`, "``", "0"}, y.Value)
	case *ast.Ident:
		id, _ := e.X.(*ast.Ident)
		if id != nil && strings.HasPrefix(strings.ToLower(id.Name), "err") {
			return y.Name == "nil" && e.Op == token.NEQ
		}
		return y.Name == "nil" && e.Op == token.EQL
	}
	return false
}

// fold is the value of a condition with what the middleware was made with. It calls nothing.
func (c *check) fold(b body, e ast.Expr) value {
	calls := false
	ast.Inspect(e, func(n ast.Node) bool {
		_, call := n.(*ast.CallExpr)
		calls = calls || call
		return !calls
	})
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		return binary(c.fold(b, x.X), c.fold(b, x.Y), x.Op)
	}
	if calls {
		return nil
	}
	return c.it.eval(b.fr, e)
}

// look reads the calls and the status codes of a statement.
func (c *check) look(b body, n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			c.denies = c.denies || n.Value == "401" || n.Value == "403"
		case *ast.SelectorExpr:
			c.denies = c.denies || n.Sel.Name == "StatusUnauthorized" || n.Sel.Name == "StatusForbidden"
		case *ast.CallExpr:
			c.call(b, n)
		}
		return true
	})
}

func (c *check) call(b body, e *ast.CallExpr) {
	sel, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr)
	if ok {
		switch {
		case strings.HasPrefix(sel.Sel.Name, "Abort"):
			c.aborts = true
		case sel.Sel.Name == "Redirect" && len(e.Args) == 2:
			to, _ := text(c.fold(b, e.Args[1]))
			c.denies = c.denies || loginPath.MatchString(to)
		}
	}
	f, ok := c.fold(b, e.Fun).(*closure)
	if !ok || f.fn == nil {
		return
	}
	args := make([]value, 0, len(e.Args))
	for _, a := range e.Args {
		v, _ := c.fold(b, a).(constant.Value)
		if v == nil {
			args = append(args, nil)
			continue
		}
		args = append(args, v)
	}
	c.function(f, c.it.bind(f, args), false)
}

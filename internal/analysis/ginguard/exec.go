package ginguard

import (
	"go/ast"
	"go/token"
	"strings"
)

const (
	// maxSteps bounds the statements followed, so that no program takes forever.
	maxSteps = 200_000
	// maxDepth bounds the calls inside calls.
	maxDepth = 40
)

// interp follows the start of a program.
type interp struct {
	prog   *program
	routes []route
	steps  int
	depth  int
	// done are the functions followed at least once, and running the ones being followed.
	done, running map[any]bool
	// branch is the conditional block being followed, 0 outside them, and branches how many there were.
	branch, branches int
}

// frame is one call of a function.
type frame struct {
	src  *source
	vars *scope
	// results are the ones of its return; one outside every condition wins.
	results  []value
	returned bool
	// branch is the conditional block where the call is.
	branch int
}

// start follows every main and then the functions that make an engine and no main reached, such as the ones that a
// library calls.
func (it *interp) start() {
	for _, mains := range []bool{true, false} {
		for _, dir := range it.prog.order {
			for _, f := range it.prog.pkgs[dir].order {
				isMain := f.recv == "" && f.decl.Name.Name == "main" && f.src.pkg.name == "main"
				if isMain != mains || it.done[f] || !mains && !makesEngine(f) {
					continue
				}
				it.call(f.closure(nil), nil)
			}
		}
	}
}

// makesEngine reports whether the function itself calls gin.New or gin.Default.
func makesEngine(f *function) bool {
	found := false
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "New" || sel.Sel.Name == "Default") {
			x, ok := sel.X.(*ast.Ident)
			found = found || ok && f.src.imports[x.Name] == ginPath
		}
		return !found
	})
	return found
}

func (it *interp) block(fr *frame, stmts []ast.Stmt) {
	outer := fr.vars
	fr.vars = newScope(outer)
	defer func() { fr.vars = outer }()
	for _, s := range stmts {
		if it.steps++; fr.returned || it.steps > maxSteps {
			return
		}
		it.stmt(fr, s)
	}
}

// maybe follows a block that may not run.
func (it *interp) maybe(fr *frame, stmts []ast.Stmt) {
	before := it.branch
	it.branches++
	it.branch = it.branches
	it.block(fr, stmts)
	it.branch = before
}

func (it *interp) stmt(fr *frame, s ast.Stmt) {
	switch s := s.(type) {
	case nil:
	case *ast.BlockStmt:
		it.block(fr, s.List)
	case *ast.LabeledStmt:
		it.stmt(fr, s.Stmt)
	case *ast.ExprStmt:
		it.eval(fr, s.X)
	case *ast.GoStmt:
		it.eval(fr, s.Call)
	case *ast.DeferStmt:
		it.eval(fr, s.Call)
	case *ast.AssignStmt:
		it.assign(fr, s)
	case *ast.DeclStmt:
		it.declare(fr, s)
	case *ast.ReturnStmt:
		it.returns(fr, s)
	default:
		it.control(fr, s)
	}
}

// control follows the statements that choose what runs.
func (it *interp) control(fr *frame, s ast.Stmt) {
	switch s := s.(type) {
	case *ast.IfStmt:
		it.conditional(fr, s)
	case *ast.ForStmt:
		it.stmt(fr, s.Init)
		it.maybe(fr, s.Body.List)
	case *ast.RangeStmt:
		it.eval(fr, s.X)
		it.maybe(fr, s.Body.List)
	case *ast.SwitchStmt:
		it.stmt(fr, s.Init)
		it.clauses(fr, s.Body)
	case *ast.TypeSwitchStmt:
		it.stmt(fr, s.Init)
		it.clauses(fr, s.Body)
	case *ast.SelectStmt:
		it.clauses(fr, s.Body)
	}
}

func (it *interp) clauses(fr *frame, body *ast.BlockStmt) {
	for _, c := range body.List {
		switch c := c.(type) {
		case *ast.CaseClause:
			it.maybe(fr, c.Body)
		case *ast.CommClause:
			it.maybe(fr, c.Body)
		}
	}
}

func (it *interp) conditional(fr *frame, s *ast.IfStmt) {
	outer := fr.vars
	fr.vars = newScope(outer)
	defer func() { fr.vars = outer }()
	it.stmt(fr, s.Init)
	is, known := truth(it.eval(fr, s.Cond))
	switch {
	case known && is:
		it.block(fr, s.Body.List)
	case known:
		it.stmt(fr, s.Else)
	default:
		it.maybe(fr, s.Body.List)
		if s.Else != nil {
			it.maybe(fr, []ast.Stmt{s.Else})
		}
	}
}

func (it *interp) returns(fr *frame, s *ast.ReturnStmt) {
	results := make([]value, 0, len(s.Results))
	for _, e := range s.Results {
		results = append(results, it.eval(fr, e))
	}
	if len(results) == 1 {
		if t, ok := results[0].(tuple); ok {
			results = t
		}
	}
	certain := it.branch == fr.branch
	if certain || fr.results == nil {
		fr.results = results
	}
	fr.returned = certain
}

func (it *interp) declare(fr *frame, s *ast.DeclStmt) {
	d, ok := s.Decl.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, spec := range d.Specs {
		v, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		values := it.values(fr, v.Values, len(v.Names))
		for i, n := range v.Names {
			if values[i] == nil && v.Type != nil {
				values[i] = it.zero(v.Type, fr.src)
			}
			fr.vars.vars[n.Name] = values[i]
		}
	}
}

func (it *interp) assign(fr *frame, s *ast.AssignStmt) {
	values := it.values(fr, s.Rhs, len(s.Lhs))
	if s.Tok != token.ASSIGN && s.Tok != token.DEFINE { // += and the like: the result is not followed
		values = make([]value, len(s.Lhs))
	}
	for i, l := range s.Lhs {
		switch l := l.(type) {
		case *ast.Ident:
			it.set(fr, l.Name, values[i], s.Tok == token.DEFINE)
		case *ast.SelectorExpr:
			if o, ok := it.eval(fr, l.X).(*object); ok {
				o.fields[l.Sel.Name] = values[i]
			}
		}
	}
}

func (it *interp) set(fr *frame, name string, v value, define bool) {
	if name == "_" {
		return
	}
	if define {
		fr.vars.vars[name] = v
		return
	}
	if !fr.vars.assign(name, v) {
		fr.src.pkg.globals[name] = v
	}
}

// values evaluates a list of expressions that gives n values.
func (it *interp) values(fr *frame, exprs []ast.Expr, n int) []value {
	out := make([]value, n)
	if len(exprs) == 1 && n > 1 {
		if t, ok := it.eval(fr, exprs[0]).(tuple); ok {
			copy(out, t)
		}
		return out
	}
	for i, e := range exprs {
		if v := it.eval(fr, e); i < n {
			out[i] = v
		}
	}
	return out
}

// zero is the value of a variable of a type without an initial one: an empty object of a struct of the project.
func (it *interp) zero(t ast.Expr, src *source) value {
	d := it.prog.structOf(t, src)
	if d == nil {
		return nil
	}
	name := typeName(t)
	if sel, ok := strip(t).(*ast.SelectorExpr); ok {
		name = sel.Sel.Name
	}
	return &object{decl: d, name: strings.TrimSpace(name), fields: map[string]value{}}
}

func strip(t ast.Expr) ast.Expr {
	if star, ok := t.(*ast.StarExpr); ok {
		return star.X
	}
	return t
}

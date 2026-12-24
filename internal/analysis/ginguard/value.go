package ginguard

import (
	"go/ast"
	"go/constant"
)

// value is what an expression gives: one of the types below, a constant.Value, or nil when it is unknown.
type value any

// group is an engine or a group of routes of Gin.
type group struct {
	prefix string
	// known is false when the prefix has a part that the code does not say.
	known  bool
	guards []guard
	// branch is the conditional block where the group was made.
	branch int
}

// object is a value of a struct of the project; its fields fill as the program gives them.
type object struct {
	decl   *structDecl
	name   string
	fields map[string]value
}

// closure is a function of the project, declared or literal, with what it can see.
type closure struct {
	typ  *ast.FuncType
	body *ast.BlockStmt
	src  *source
	// id tells a function from another one.
	id any
	// outer are the variables around a literal.
	outer *scope
	recv  value
	fn    *function
	// label is the name to show: the one of the function that made it, if any.
	label string
}

// external is what a library gives. hint has every name in its expression, to tell what it is about.
type external struct{ label, hint string }

type list []value

// tuple are the results of a call with more than one.
type tuple []value

// scope are the variables of a block.
type scope struct {
	vars  map[string]value
	outer *scope
}

func newScope(outer *scope) *scope { return &scope{vars: map[string]value{}, outer: outer} }

func (s *scope) lookup(name string) (value, bool) {
	for ; s != nil; s = s.outer {
		if v, ok := s.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

// assign changes the closest variable with the name and reports whether there is one.
func (s *scope) assign(name string, v value) bool {
	for ; s != nil; s = s.outer {
		if _, ok := s.vars[name]; ok {
			s.vars[name] = v
			return true
		}
	}
	return false
}

func text(v value) (string, bool) {
	c, ok := v.(constant.Value)
	if !ok || c.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(c), true
}

// truth returns the value of a constant condition; known is false when the code does not say it.
func truth(v value) (is, known bool) {
	c, ok := v.(constant.Value)
	if !ok || c.Kind() != constant.Bool {
		return false, false
	}
	return constant.BoolVal(c), true
}

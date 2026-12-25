package jscheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// maxDepth bounds the functions that are followed from a handler, one inside the other.
const maxDepth = 3

// maxSteps bounds the calls and names that are followed in one route.
const maxSteps = 5000

// rule is one check on a field.
type rule struct {
	field string
	kind  model.RuleKind
	value string
	mod   *module
	line  int
}

// reader reads the handlers of one route.
type reader struct {
	space *space
	uri   string
	rules []rule
	steps int
	// parents are the fields that have others inside, and wanted the values that must be stored already.
	parents, wanted map[string]bool
}

// handler reads one function of a route.
func (r *reader) handler(fn entity) {
	if !isFunction(fn.node) {
		if _, links := fn.mod.chain(fn.node); fn.node.Kind() == "call_expression" {
			r.chain(&frame{mod: fn.mod}, links)
			return
		}
		r.once(func() { r.strategy(fn) })
		return
	}
	if len(params(fn.node)) > 3 { // the ones for errors: (err, req, res, next)
		return
	}
	given := []value{{kind: request}, {kind: response}, {kind: next}}
	r.once(func() { r.function(&frame{mod: fn.mod, fn: fn.node, given: given}, fn.node) })
}

// once reads one function that decides about the form. A value that it also needs to find, as a login does, is not one
// that must be new.
func (r *reader) once(read func()) {
	from, before := len(r.rules), r.wanted
	r.wanted = map[string]bool{}
	read()
	added := slices.DeleteFunc(slices.Clone(r.rules[from:]), func(x rule) bool {
		return x.kind == model.RuleUnique && r.wanted[x.field]
	})
	r.rules, r.wanted = append(r.rules[:from:from], added...), before
}

// clear returns the rules with the name that a page gives to their fields: the one of user.email is email. The ones of
// an object with fields inside, and of two fields with the same name in different objects, are left out.
func (r *reader) clear() []rule {
	paths := map[string]string{}
	mixed := map[string]bool{}
	for _, x := range r.rules {
		name := lastPart(x.field)
		if other, ok := paths[name]; ok && other != x.field {
			mixed[name] = true
		}
		paths[name] = x.field
	}
	var out []rule
	for _, x := range r.rules {
		name := lastPart(x.field)
		if r.parents[x.field] || mixed[name] || name != x.field && vague.MatchString(name) {
			continue
		}
		x.field = name
		out = append(out, x)
	}
	return out
}

// vague matches the names inside an object that no page gives to a field.
var vague = regexp.MustCompile(`(?i)^(_?id|data|value|key|type|attributes|length)$`)

func lastPart(path string) string { return path[strings.LastIndexByte(path, '.')+1:] }

// function reads the body of the function of a frame, or of one written inside it.
func (r *reader) function(f *frame, fn *ts.Node) {
	if b := fn.ChildByFieldName("body"); b == nil {
		return // only declared, in TypeScript
	} else if b.Kind() == "statement_block" {
		r.path(f, named(b))
	} else {
		r.follow(f, b)
	}
}

// path reads the statements that a form goes through to be accepted. It returns false when the ones that come after
// may not be for every form.
func (r *reader) path(f *frame, list []*ts.Node) bool {
	for i, s := range list {
		switch s.Kind() {
		case "if_statement":
			if !r.choice(f, s, list[i+1:]) {
				return false
			}
		case "statement_block":
			if !r.path(f, named(s)) {
				return false
			}
		case "try_statement":
			if !r.path(f, named(s.ChildByFieldName("body"))) {
				return false
			}
		case "expression_statement", "return_statement":
			r.follow(f, expression(s))
			if s.Kind() == "return_statement" {
				return false
			}
		case "throw_statement":
			return false
		case "lexical_declaration", "variable_declaration":
			for _, d := range named(s) {
				r.follow(f, d.ChildByFieldName("value"))
			}
		}
	}
	return true
}

// choice reads an if: the one whose branch refuses the form says what is wrong, and the one whose else does it says
// what is right. rest are the statements after it.
func (r *reader) choice(f *frame, n *ts.Node, rest []*ts.Node) bool {
	test := n.ChildByFieldName("condition")
	yes, no := statements(n.ChildByFieldName("consequence")), statements(n.ChildByFieldName("alternative"))
	trailing := false
	if n.ChildByFieldName("alternative") == nil && leaves(yes) && simple(rest) {
		no, trailing = rest, true // if (right) { save(); return } refuse()
	}
	bad, good := r.refuses(f, yes), r.refuses(f, no)
	switch {
	case bad > good:
		r.test(f, test, false, several(f, test, bad))
		return trailing || r.path(f, no)
	case good > bad:
		r.test(f, test, true, several(f, test, good))
		return r.path(f, yes) && !trailing
	case bad > accepted:
		return false
	}
	if v := r.value(f, test, 0); v.kind == field { // if (phone) { ... } checks a field that may be empty
		from := len(r.rules)
		r.path(f, yes)
		r.rules = append(r.rules[:from:from], slices.DeleteFunc(slices.Clone(r.rules[from:]), func(o rule) bool {
			return o.field != v.field || o.kind == model.RuleRequired
		})...)
	}
	return !r.fields(f, test) || !r.exits(f, n)
}

// exits reports whether something inside an if ends the function without refusing the form.
func (r *reader) exits(f *frame, n *ts.Node) bool {
	if isFunction(n) {
		return false
	}
	if n.Kind() == "return_statement" {
		branch := []*ts.Node{n}
		if p := n.Parent(); p.Kind() == "statement_block" {
			branch = named(p)
		}
		return r.refuses(f, branch) < refused
	}
	return slices.ContainsFunc(named(n), func(c *ts.Node) bool { return r.exits(f, c) })
}

// several takes for a refusal the answer to a condition with several parts: "if (!name || !email) return res.end()"
// has no other use, while the answer to one empty field may be another way of using the form.
func several(f *frame, test *ts.Node, level refusal) refusal {
	if n := bare(test); level == answered && n.Kind() == "binary_expression" {
		if op := f.mod.text(n.ChildByFieldName("operator")); op == "||" || op == "&&" {
			return returned
		}
	}
	return level
}

// leaves reports whether a branch ends the function.
func leaves(branch []*ts.Node) bool {
	return slices.ContainsFunc(branch, func(s *ts.Node) bool {
		return s.Kind() == "return_statement" || s.Kind() == "throw_statement"
	})
}

// simple reports whether some statements have no other branches.
func simple(list []*ts.Node) bool {
	return len(list) > 0 && !slices.ContainsFunc(list, func(s *ts.Node) bool {
		return s.Kind() != "expression_statement" && s.Kind() != "return_statement" && s.Kind() != "throw_statement"
	})
}

// iterators are the methods that run a function for each thing of a list, or for an error.
var iterators = []string{"forEach", "map", "filter", "some", "every", "find", "reduce", "catch", "finally", "flatMap"}

// follow reads the functions that a statement runs: the ones written in it, that go on when something is done, and the
// ones of the project that get the form.
func (r *reader) follow(f *frame, n *ts.Node) {
	n = bare(n)
	if n == nil {
		return
	}
	if n.Kind() == "assignment_expression" {
		r.follow(f, n.ChildByFieldName("right"))
		return
	}
	if n.Kind() == "call_expression" && !r.started(f, n) {
		r.run(f, n)
	}
}

// run reads the functions that a call runs.
func (r *reader) run(f *frame, n *ts.Node) {
	on, name := f.mod.callee(n)
	if on != nil && on.Kind() == "call_expression" {
		r.follow(f, on)
	}
	for _, a := range args(n) {
		if isFunction(a) && !slices.Contains(iterators, name) {
			r.function(f, a)
		}
	}
	r.session(f, n)
	if in := r.call(f, n); in != nil && caught(n) && slices.ContainsFunc(in.given, func(v value) bool {
		return v.kind == body || v.kind == field || v.kind == object || v.kind == request
	}) {
		r.function(in, in.fn)
	}
}

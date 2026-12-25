package jscheck

import (
	"regexp"
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// emptiness is a condition on something: that it has things inside, or only that it is there.
type emptiness struct {
	of *ts.Node
	// inside says that the condition counts what there is inside, as a length does.
	inside bool
	// positive says that the condition is true when there is something.
	positive bool
}

// emptiness reads errors, errors.length > 0, Object.keys(errors).length === 0 and isEmpty(errors).
func (m *module) emptiness(n *ts.Node) emptiness {
	n = bare(n)
	switch n.Kind() {
	case "unary_expression":
		if m.text(n.ChildByFieldName("operator")) == "!" {
			e := m.emptiness(n.ChildByFieldName("argument"))
			e.positive = !e.positive
			return e
		}
	case "binary_expression":
		side := m.text(n.ChildByFieldName("operator")) + m.text(n.ChildByFieldName("right"))
		if some, ok := counted[side]; ok {
			if e := m.emptiness(n.ChildByFieldName("left")); e.inside {
				e.positive = e.positive == some
				return e
			}
		}
	case "member_expression":
		if m.text(n.ChildByFieldName("property")) == "length" {
			return emptiness{m.listed(bare(n.ChildByFieldName("object"))), true, true}
		}
	case "call_expression":
		if _, name := m.callee(n); name == "isEmpty" && len(args(n)) == 1 {
			return emptiness{bare(args(n)[0]), true, false}
		}
	}
	return emptiness{n, false, true}
}

// counted are the comparisons of a length that say whether there is something.
var counted = map[string]bool{">0": true, "!==0": true, "!=0": true, ">=1": true, "===0": false, "==0": false,
	"<1": false}

// listed returns the object of Object.keys(errors), or the expression itself.
func (m *module) listed(n *ts.Node) *ts.Node {
	on, name := m.callee(n)
	if on != nil && m.text(on) == "Object" && len(args(n)) == 1 &&
		slices.Contains([]string{"keys", "values", "entries"}, name) {
		return bare(args(n)[0])
	}
	return n
}

// judged reads a condition on what a function of the project returned about the form, and reports whether it is one:
// const { errors, isValid } = validate(req.body); if (!isValid) refuse().
func (r *reader) judged(f *frame, n *ts.Node, good bool, level refusal) bool {
	e := f.mod.emptiness(n)
	call, part := f.mod.returnedBy(e.of)
	if call == nil {
		return false
	}
	in := r.call(f, call)
	if in == nil {
		return false
	}
	if level == answered && !e.inside && !failureName.MatchString(f.mod.text(n)) {
		return false // const next = nextStep(req.body); if (next) return res.redirect(next)
	}
	some := good == e.positive
	if r.noted(in, part, e.inside, some) {
		return true
	}
	if e.inside || part == "" {
		return false
	}
	r.outcome(in, part, some, level)
	return true
}

// returnedBy returns the call that gave a value, and the part of its answer that the value is.
func (m *module) returnedBy(n *ts.Node) (call *ts.Node, part string) {
	if n.Kind() == "member_expression" {
		part = m.text(n.ChildByFieldName("property"))
		if n = bare(n.ChildByFieldName("object")); n.Kind() != "identifier" {
			return nil, ""
		}
	}
	if n.Kind() == "identifier" {
		b := m.lookup(n)
		if b == nil || b.value == nil || len(b.path) > 1 || len(b.path) == 1 && part != "" {
			return nil, ""
		}
		if len(b.path) == 1 {
			part = b.path[0]
		}
		n = bare(b.value)
	}
	if n.Kind() != "call_expression" {
		return nil, ""
	}
	return n, part
}

// noted reads a function that notes the errors in a variable and returns it, or whether it has some. some says that
// there must be something in what it returns, and inside that who asks looks at what it has.
func (r *reader) noted(f *frame, part string, inside, some bool) bool {
	last := lastReturn(f.fn)
	if last == nil {
		return false
	}
	if part != "" {
		all, whole := f.mod.members(last)
		i := slices.IndexFunc(all, func(m member) bool { return m.name == part })
		if last.Kind() != "object" || !whole || i < 0 {
			return false
		}
		last = bare(all[i].value)
	}
	if e := f.mod.emptiness(last); e.of.Id() != last.Id() {
		if inside {
			return false
		}
		last, inside, some = e.of, e.inside, some == e.positive
	}
	if last.Kind() != "identifier" && last.Kind() != "shorthand_property_identifier" {
		return false
	}
	name := f.mod.text(last)
	all := f.mod.scopes[f.fn.Id()][name]
	if len(all) == 0 || !starts(f.mod, all[0], inside, some) {
		return false
	}
	in := *f
	in.notes = name
	r.function(&in, f.fn)
	return true
}

// starts reports whether a variable begins as one without errors, for who looks inside it or only at its value.
func starts(m *module, b binding, inside, some bool) bool {
	if b.at.Kind() != "variable_declarator" || len(b.path) > 0 {
		return false
	}
	if b.value == nil {
		return !inside && !some
	}
	switch v := bare(b.value); v.Kind() {
	case "true":
		return !inside && some
	case "object", "array":
		return inside && !some && len(named(v)) == 0
	default:
		return !inside && !some && m.nothing(v)
	}
}

// lastReturn returns the last expression of a function.
func lastReturn(fn *ts.Node) *ts.Node {
	b := fn.ChildByFieldName("body")
	if b == nil || b.Kind() != "statement_block" {
		return nil
	}
	list := named(b)
	if len(list) == 0 || list[len(list)-1].Kind() != "return_statement" {
		return nil
	}
	return bare(first(named(list[len(list)-1])))
}

// memberOf is the variable of errors.email, errors['email'] and errors.
var memberOf = regexp.MustCompile(`^\w+`)

// counts reports whether an error noted in a variable refuses the form. The one of a function that a handler calls
// needs that the function itself refuses because of it, or that who calls does.
func (r *reader) counts(f *frame, target *ts.Node) bool {
	name := memberOf.FindString(f.mod.text(target))
	if f.depth == 0 || f.fn == nil || name == f.notes && name != "" {
		return true
	}
	all := f.mod.scopes[f.fn.Id()][name]
	if len(all) == 0 || all[0].fn != nil {
		return true // the one of who calls
	}
	settled := false
	walk(f.fn.ChildByFieldName("body"), func(n *ts.Node) {
		if n.Kind() != "if_statement" || settled {
			return
		}
		if of := f.mod.emptiness(n.ChildByFieldName("condition")).of; f.mod.text(of) == name {
			settled = slices.ContainsFunc(statements(n.ChildByFieldName("consequence")), func(s *ts.Node) bool {
				if s.Kind() == "throw_statement" {
					return true
				}
				e := bare(expression(s))
				return e != nil && e.Kind() == "call_expression" && r.refusalCall(f, e) > accepted
			})
		}
	})
	return settled
}

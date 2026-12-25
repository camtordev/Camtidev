package jscheck

import (
	"regexp"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// kind says what a value of a handler is.
type kind int

const (
	unknown kind = iota
	request
	response
	next
	body
	field  // one field of the form
	object // an object written in the code
	done   // the last parameter of a strategy of passport
	meta   // the second parameter of a check of express-validator, with the request
)

// value is what an expression holds; the zero value is unknown.
type value struct {
	kind kind
	// field is the name of the field.
	field string
	// node and frame are the object and where it is written.
	node  *ts.Node
	frame *frame
}

// frame is one call to a function: the values of its parameters.
type frame struct {
	mod *module
	fn  *ts.Node
	// given are the values of the arguments, and depth how many calls there are from the handler.
	given []value
	depth int
	// notes is the variable where the function keeps the errors that its caller refuses the form for.
	notes string
}

// cleaners matches the functions that return the same field, only cleaner.
var cleaners = regexp.MustCompile(`(?i)^(trim(start|end|left|right)?|to(locale)?(lower|upper)case|tostring|` +
	`normalize(email)?|escape\w*|sanitize\w*|clean\w*|striptags|string)$`)

// value returns what an expression holds.
func (r *reader) value(f *frame, n *ts.Node, hops int) value {
	n = bare(n)
	if n == nil || hops > maxHops {
		return value{}
	}
	switch n.Kind() {
	case "identifier", "shorthand_property_identifier":
		return r.variable(f, n, hops)
	case "member_expression":
		return r.of(r.value(f, n.ChildByFieldName("object"), hops+1), f.mod.text(n.ChildByFieldName("property")), hops)
	case "subscript_expression":
		if name, ok := f.mod.literal(n.ChildByFieldName("index")); ok {
			return r.of(r.value(f, n.ChildByFieldName("object"), hops+1), name, hops)
		}
	case "object":
		return value{kind: object, node: n, frame: f}
	case "binary_expression": // req.body.name || ''
		op := f.mod.text(n.ChildByFieldName("operator"))
		if (op == "||" || op == "??") && f.mod.nothing(n.ChildByFieldName("right")) {
			return r.value(f, n.ChildByFieldName("left"), hops+1)
		}
	case "call_expression":
		return r.cleaned(f, n, hops)
	}
	return value{}
}

// cleaned returns the field of email.trim(), validator.escape(email) or String(email).
func (r *reader) cleaned(f *frame, n *ts.Node, hops int) value {
	on, name := f.mod.callee(n)
	given := args(n)
	if name == "slice" || name == "substring" { // cut at the end
		if from, ok := r.space.number(f.mod, first(given)); !ok || from != 0 {
			return value{}
		}
	} else if !cleaners.MatchString(name) {
		return value{}
	}
	if on != nil {
		if v := r.value(f, on, hops+1); v.kind == field {
			return v
		}
	}
	if v := r.value(f, first(given), hops+1); v.kind == field {
		return v
	}
	return value{}
}

func first(list []*ts.Node) *ts.Node {
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// of returns a member of a value.
func (r *reader) of(v value, name string, hops int) value {
	switch v.kind {
	case meta:
		if name == "req" {
			return value{kind: request}
		}
	case request:
		if name == "body" {
			return value{kind: body}
		}
	case body:
		if fieldName.MatchString(name) {
			return value{kind: field, field: name}
		}
	case field: // req.body.user.email
		if fieldName.MatchString(name) && name != "length" && !strings.Contains(v.field, ".") {
			if r.parents == nil {
				r.parents = map[string]bool{}
			}
			r.parents[v.field] = true
			return value{kind: field, field: v.field + "." + name}
		}
	case object:
		return r.property(v, name, hops)
	}
	return value{}
}

// property returns a member of an object, also when it comes from another one: {...req.body.user, demo: false}.
func (r *reader) property(v value, name string, hops int) value {
	if hops > maxHops {
		return value{}
	}
	var out value
	for _, c := range named(v.node) {
		if c.Kind() == "spread_element" {
			out = r.of(r.value(v.frame, first(named(c)), hops+1), name, hops+1)
			continue
		}
		key, given := c.ChildByFieldName("key"), c.ChildByFieldName("value")
		if c.Kind() == "shorthand_property_identifier" {
			key, given = c, c
		}
		said, quoted := v.frame.mod.literal(key)
		if !quoted {
			said = v.frame.mod.text(key)
		}
		if said == name {
			out = r.value(v.frame, given, hops+1)
		}
	}
	return out
}

var fieldName = regexp.MustCompile(`^[A-Za-z_][\w-]*$`)

// variable returns what a name holds where it is used.
func (r *reader) variable(f *frame, n *ts.Node, hops int) value {
	b := f.mod.lookup(n)
	if b == nil {
		return value{}
	}
	var v value
	switch {
	case b.fn != nil && f.fn != nil && b.fn.Id() == f.fn.Id():
		if b.param < len(f.given) {
			v = f.given[b.param]
		}
	case b.value != nil:
		v = r.value(f, b.value, hops+1)
	}
	for _, name := range b.path {
		v = r.of(v, name, hops)
	}
	return v
}

// call returns the frame of a call to a function of the project, or nil when it is not one or is too deep.
func (r *reader) call(f *frame, n *ts.Node) *frame {
	fn := r.space.eval(entity{f.mod, bare(n.ChildByFieldName("function"))}, 0)
	if !fn.known() || !isFunction(fn.node) || f.depth >= maxDepth || r.steps >= maxSteps {
		return nil
	}
	r.steps++
	in := &frame{mod: fn.mod, fn: fn.node, depth: f.depth + 1}
	for _, a := range args(n) {
		if a.Kind() == "spread_element" {
			return nil
		}
		in.given = append(in.given, r.value(f, a, 0))
	}
	return in
}

// fields reports whether an expression uses a field of the form.
func (r *reader) fields(f *frame, n *ts.Node) bool {
	found, parents := false, r.parents
	r.parents = nil // email.trim is not a field inside another
	defer func() { r.parents = parents }()
	walk(n, func(c *ts.Node) {
		switch c.Kind() {
		case "identifier", "member_expression", "subscript_expression":
			k := r.value(f, c, 0).kind
			found = found || k == field || k == body
		}
	})
	return found
}

// nothing reports whether an expression is an empty value: "", null, undefined, false, 0 or [].
func (m *module) nothing(n *ts.Node) bool {
	n = bare(n)
	if n == nil {
		return true
	}
	switch n.Kind() {
	case "null", "undefined", "false":
		return true
	case "array":
		return len(named(n)) == 0
	case "number":
		return m.text(n) == "0"
	case "string", "template_string":
		text, ok := m.literal(n)
		return ok && text == ""
	case "identifier":
		return m.text(n) == "undefined"
	}
	return false
}

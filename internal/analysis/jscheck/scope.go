package jscheck

import (
	"slices"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis/codefile"
)

// binding is one place that gives a value to a name.
type binding struct {
	// value is the expression, function or class; nil when the value comes from an import, a call or a loop.
	value *ts.Node
	// path is what the name takes of the value: "body", "email" for const {body: {email}} = req.
	path []string
	// source is the module of an import.
	source string
	// fn and param are the function that has the name as a parameter, and its position.
	fn    *ts.Node
	param int
	// at is the place, and from the position of the source where the name already has the value.
	at   *ts.Node
	from uint
}

// module is one file with its names.
type module struct {
	file *codefile.File
	root *ts.Node
	// scopes are the names of each function and of the file, by the id of the node.
	scopes map[uintptr]map[string][]binding
	// exports are what the file gives to others by name; "=" is the one of module.exports.
	exports map[string]*ts.Node
	// assigned are the members given to an object after its declaration: "middleware.isLoggedIn".
	assigned map[string]*ts.Node
}

func newModule(f *codefile.File, root *ts.Node) *module {
	m := &module{file: f, root: root, scopes: map[uintptr]map[string][]binding{}, exports: map[string]*ts.Node{},
		assigned: map[string]*ts.Node{}}
	walk(root, m.declare)
	return m
}

// scopeOf returns the function, or the file, that has a node inside.
func scopeOf(n *ts.Node) *ts.Node {
	for p := n.Parent(); ; p = p.Parent() {
		if p == nil {
			return nil
		}
		if isFunction(p) || p.Kind() == "program" {
			return p
		}
	}
}

// declare notes the names that a node declares.
func (m *module) declare(n *ts.Node) {
	if isFunction(n) {
		for i, p := range params(n) {
			m.bind(n, p, binding{fn: n, param: i, at: n, from: n.StartByte()})
		}
	}
	scope := scopeOf(n)
	if scope == nil {
		return
	}
	switch n.Kind() {
	case "function_declaration", "generator_function_declaration", "class_declaration":
		m.bind(scope, n.ChildByFieldName("name"), binding{value: n, at: n, from: scope.StartByte()})
	case "variable_declarator":
		if value := n.ChildByFieldName("value"); value != nil {
			m.bind(scope, n.ChildByFieldName("name"), binding{value: value, at: n, from: n.EndByte()})
		}
	case "assignment_expression":
		m.assign(scope, n)
	case "augmented_assignment_expression", "for_in_statement":
		m.bind(scope, n.ChildByFieldName("left"), binding{at: n, from: n.StartByte()})
	case "catch_clause":
		m.bind(scope, n.ChildByFieldName("parameter"), binding{at: n, from: n.StartByte()})
	case "import_statement":
		m.imported(scope, n)
	case "export_statement":
		m.exported(n)
	}
}

// bind notes the names of a pattern.
func (m *module) bind(scope, pattern *ts.Node, b binding) {
	if pattern == nil {
		return
	}
	inside := func(name string) binding {
		in := b
		in.path = append(slices.Clone(b.path), name)
		return in
	}
	switch pattern.Kind() {
	case "identifier", "shorthand_property_identifier_pattern", "type_identifier":
		names := m.scopes[scope.Id()]
		if names == nil {
			names = map[string][]binding{}
			m.scopes[scope.Id()] = names
		}
		names[m.text(pattern)] = append(names[m.text(pattern)], b)
	case "assignment_pattern", "object_assignment_pattern":
		left := pattern.ChildByFieldName("left")
		if left != nil && left.Kind() == "shorthand_property_identifier_pattern" {
			b = inside(m.text(left))
		}
		m.bind(scope, left, b)
	case "array_pattern":
		for i, p := range named(pattern) {
			m.bind(scope, p, inside(string(rune('0'+i%10))))
		}
	case "object_pattern":
		for _, p := range named(pattern) {
			switch p.Kind() {
			case "shorthand_property_identifier_pattern":
				m.bind(scope, p, inside(m.text(p)))
			case "pair_pattern":
				key, quoted := m.literal(p.ChildByFieldName("key"))
				if !quoted {
					key = m.text(p.ChildByFieldName("key"))
				}
				m.bind(scope, p.ChildByFieldName("value"), inside(key))
			case "object_assignment_pattern":
				m.bind(scope, p, b)
			}
		}
	}
}

// assign notes a value given to a name, to a member of an object or to what the file exports.
func (m *module) assign(scope, n *ts.Node) {
	left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
	if left.Kind() != "member_expression" {
		m.bind(scope, left, binding{value: right, at: n, from: n.EndByte()})
		return
	}
	object, name := m.text(left.ChildByFieldName("object")), m.text(left.ChildByFieldName("property"))
	switch {
	case object == "module" && name == "exports":
		m.exports["="] = right
	case object == "module.exports" || object == "exports":
		m.exports[name] = right
	case scope.Kind() == "program":
		m.assigned[object+"."+name] = right
	}
}

func (m *module) imported(scope, n *ts.Node) {
	source, _ := m.literal(n.ChildByFieldName("source"))
	walk(n, func(c *ts.Node) {
		b := binding{source: source, at: n, from: scope.StartByte()}
		switch c.Kind() {
		case "import_clause":
			b.path = []string{"default"}
			if first := named(c); len(first) > 0 && first[0].Kind() == "identifier" {
				m.bind(scope, first[0], b)
			}
		case "namespace_import":
			m.bind(scope, named(c)[0], b)
		case "import_specifier":
			name, alias := c.ChildByFieldName("name"), c.ChildByFieldName("alias")
			b.path = []string{m.text(name)}
			if alias == nil {
				alias = name
			}
			m.bind(scope, alias, b)
		}
	})
}

func (m *module) exported(n *ts.Node) {
	if v := n.ChildByFieldName("value"); v != nil {
		m.exports["default"] = v
		return
	}
	if d := n.ChildByFieldName("declaration"); d != nil {
		if name := d.ChildByFieldName("name"); name != nil {
			m.exports[m.text(name)] = d
			if n.ChildCount() > 1 && n.Child(1).Kind() == "default" {
				m.exports["default"] = d
			}
			return
		}
		for _, v := range named(d) {
			if v.Kind() == "variable_declarator" && v.ChildByFieldName("value") != nil {
				m.exports[m.text(v.ChildByFieldName("name"))] = v.ChildByFieldName("value")
			}
		}
		return
	}
	if n.ChildByFieldName("source") != nil {
		return
	}
	walk(n, func(c *ts.Node) {
		if c.Kind() != "export_specifier" {
			return
		}
		name := c.ChildByFieldName("name")
		alias := c.ChildByFieldName("alias")
		if alias == nil {
			alias = name
		}
		m.exports[m.text(alias)] = name
	})
}

// branches are the nodes whose inside may not run.
var branches = []string{"if_statement", "switch_statement", "for_statement", "for_in_statement", "while_statement",
	"do_statement", "ternary_expression", "catch_clause"}

// lookup returns what gives its value to a name where n uses it, or nil when it is not known or depends on a branch.
func (m *module) lookup(n *ts.Node) *binding {
	name := m.text(n)
	for scope := scopeOf(n); scope != nil; scope = scopeOf(scope) {
		all := m.scopes[scope.Id()][name]
		if len(all) == 0 {
			continue
		}
		var last *binding
		for i := range all {
			if all[i].from <= n.StartByte() && (last == nil || all[i].from >= last.from) {
				last = &all[i]
			}
		}
		if last == nil && len(all) == 1 {
			last = &all[0] // used in a function that runs after the declaration
		}
		if last == nil || last.fn == nil && doubtful(last.at, n, scope) {
			return nil
		}
		return last
	}
	return nil
}

// doubtful reports whether the place that gives a value may not run before n: it is in a branch or in a function where
// n is not.
func doubtful(at, n, scope *ts.Node) bool {
	for p := at.Parent(); p != nil && p.Id() != scope.Id(); p = p.Parent() {
		inside := p.StartByte() <= n.StartByte() && n.EndByte() <= p.EndByte()
		if !inside && (isFunction(p) || slices.Contains(branches, p.Kind())) {
			return true
		}
	}
	return false
}

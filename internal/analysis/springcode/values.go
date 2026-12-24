package springcode

import (
	"slices"
	"strings"
	"unicode"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// input is a value that the visitor sends: an attribute of the object that a method takes, or a parameter of a
// controller. scope and name are the ones of the subject of a field.
type input struct{ scope, name string }

// method is a method being read, with the types and the first values of its variables.
type method struct {
	p    *project
	file *javaFile
	node *ts.Node
	// types are the classes of the project by variable.
	types map[string]string
	// params are the inputs of the parameters that come alone.
	params map[string]input
	values map[string]*ts.Node
}

func (p *project) method(f *javaFile, n *ts.Node) *method {
	m := &method{p: p, file: f, node: n, types: map[string]string{}, params: map[string]input{},
		values: map[string]*ts.Node{}}
	scope := f.className(n) + "@" + f.field(n, "name")
	for _, param := range named(n.ChildByFieldName("parameters")) {
		m.param(param, scope, writes(f, n))
	}
	each(n.ChildByFieldName("body"), "local_variable_declaration", func(d *ts.Node) {
		for _, v := range named(d) {
			if v.Kind() != "variable_declarator" {
				continue
			}
			m.typed(f.field(v, "name"), f.field(d, "type"))
			if value := v.ChildByFieldName("value"); value != nil {
				m.values[f.field(v, "name")] = value
			}
		}
	})
	return m
}

func (m *method) typed(name, class string) {
	if _, ok := m.p.types[class]; ok {
		m.types[name] = class
	}
}

// param records a parameter. The one of a request that only asks, such as "is this email free?", is not a field.
func (m *method) param(param *ts.Node, scope string, writes bool) {
	name := m.file.field(param, "name")
	m.typed(name, m.file.field(param, "type"))
	for _, a := range m.file.annotations(param) {
		if a.name != "RequestParam" || !writes {
			continue
		}
		field := name
		for _, key := range []string{"value", "name"} {
			if v := m.file.argument(a, key); v != nil {
				texts, ok := m.p.texts(expr{file: m.file, class: m.file.className(m.node), node: v}, 0)
				if !ok || len(texts) != 1 {
					return
				}
				field = texts[0]
			}
		}
		if !strings.Contains(field, ".") {
			m.params[name] = input{scope: scope, name: field}
		}
	}
}

// writes reports whether a method answers to a form that is sent.
func writes(f *javaFile, n *ts.Node) bool {
	return slices.ContainsFunc(f.annotations(n), func(a annotation) bool {
		return slices.Contains([]string{"PostMapping", "PutMapping", "PatchMapping"}, a.name) ||
			a.name == "RequestMapping" && strings.Contains(f.text(f.argument(a, "method")), "POST")
	})
}

// cleaners return the same text of a value without its spaces or its capital letters.
var cleaners = []string{"trim", "strip", "toLowerCase", "toUpperCase", "toString"}

// input returns the value of the visitor that an expression reads: user.getEmail(), user.email(), user.email, a
// parameter, or a variable with one of them.
func (m *method) input(n *ts.Node, hops int) (input, bool) {
	n = unparen(n)
	if n == nil || hops > maxHops {
		return input{}, false
	}
	switch n.Kind() {
	case kindIdentifier:
		name := m.file.text(n)
		if in, ok := m.params[name]; ok {
			return in, true
		}
		return m.input(m.values[name], hops+1)
	case kindField:
		return m.attribute(n.ChildByFieldName("object"), m.file.field(n, "field"))
	case kindCall:
		object, name := n.ChildByFieldName("object"), m.file.field(n, "name")
		if slices.Contains(cleaners, name) {
			return m.input(object, hops+1)
		}
		if len(args(n)) == 0 {
			return m.attribute(object, property(name))
		}
	}
	return input{}, false
}

// attribute is a field of the class of a variable.
func (m *method) attribute(object *ts.Node, field string) (input, bool) {
	if object == nil || object.Kind() != kindIdentifier {
		return input{}, false
	}
	class, ok := m.types[m.file.text(object)]
	if !ok || !m.p.has(class, field) {
		return input{}, false
	}
	return input{scope: class, name: field}, true
}

// property is the attribute that a method reads: email for getEmail and for email, as the ones of a record.
func property(name string) string {
	rest, ok := strings.CutPrefix(name, "get")
	if !ok || rest == "" || !unicode.IsUpper(rune(rest[0])) {
		return name
	}
	return lowerFirst(rest)
}

func lowerFirst(s string) string {
	if len(s) > 1 && unicode.IsUpper(rune(s[1])) { // URL stays as it is, as in a Java bean
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

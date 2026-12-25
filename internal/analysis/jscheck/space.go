package jscheck

import (
	"path"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// maxHops bounds how many names are followed to find a value.
const maxHops = 12

// extensions are the files that a module without extension may be.
var extensions = []string{"", ".js", ".ts", ".mjs", ".cjs", "/index.js", "/index.ts", "/index.mjs", "/index.cjs"}

// entity is a node of a module, or the whole module when the node is nil. The zero value is unknown.
type entity struct {
	mod  *module
	node *ts.Node
}

func (e entity) known() bool { return e.mod != nil }

// space is every module of the application.
type space struct {
	modules map[string]*module
	order   []string
	// passed are the arguments of the only call to a function, by the id of the function: the application and the
	// controller of require('./routes')(app, controller). A function called twice has nil.
	passed map[uintptr][]entity
	// strategies are the ones of passport-local, by name.
	strategies map[string]entity
}

// link finds the arguments of the functions that a module gives to another one, and the strategies of passport.
func (s *space) link() {
	s.passed, s.strategies = map[uintptr][]entity{}, map[string]entity{}
	for _, rel := range s.order {
		m := s.modules[rel]
		walk(m.root, func(n *ts.Node) {
			if n.Kind() != "call_expression" || scopeOf(n) == nil {
				return
			}
			s.register(m, n)
			given := args(n)
			fn := s.eval(entity{m, bare(n.ChildByFieldName("function"))}, 0)
			if len(given) == 0 || !fn.known() || !isFunction(fn.node) {
				return
			}
			if _, again := s.passed[fn.node.Id()]; again {
				s.passed[fn.node.Id()] = nil
				return
			}
			list := make([]entity, len(given))
			for i, a := range given {
				list[i] = entity{m, a}
			}
			s.passed[fn.node.Id()] = list
		})
	}
}

// module returns the file that a relative path means from another file.
func (s *space) module(from *module, spec string) entity {
	if !strings.HasPrefix(spec, ".") {
		return entity{}
	}
	base := path.Join(path.Dir(from.file.Rel), spec)
	for _, ext := range extensions {
		if m := s.modules[base+ext]; m != nil {
			return entity{mod: m}
		}
	}
	if m := s.modules[strings.TrimSuffix(base, ".js")+".ts"]; m != nil {
		return entity{mod: m}
	}
	return entity{}
}

// eval follows the names of an expression to the function, object, class or literal that it is.
func (s *space) eval(e entity, hops int) entity {
	if !e.known() || hops > maxHops {
		return entity{}
	}
	if e.node == nil { // a module used as a value is its main export
		for _, name := range []string{"=", "default"} {
			if v := e.mod.exports[name]; v != nil {
				return s.eval(entity{e.mod, v}, hops+1)
			}
		}
		return e
	}
	n := bare(e.node)
	switch n.Kind() {
	case "identifier", "shorthand_property_identifier":
		return s.eval(s.named(e.mod, n, hops), hops+1)
	case "assignment_expression":
		return s.eval(entity{e.mod, n.ChildByFieldName("right")}, hops+1)
	case "member_expression":
		return s.eval(s.member(entity{e.mod, n.ChildByFieldName("object")}, e.mod.text(n.ChildByFieldName("property")),
			hops+1), hops+1)
	case "call_expression":
		object, name := e.mod.callee(n)
		if object != nil && name == "bind" {
			return s.eval(entity{e.mod, object}, hops+1)
		}
		if required := s.required(e.mod, n); required.known() {
			return s.eval(required, hops+1)
		}
	}
	return entity{e.mod, n}
}

// required returns the module of a call to require.
func (s *space) required(m *module, n *ts.Node) entity {
	object, name := m.callee(n)
	if given := args(n); object == nil && name == "require" && len(given) == 1 {
		if spec, ok := m.literal(given[0]); ok {
			return s.module(m, spec)
		}
	}
	return entity{}
}

// named returns the value of a name, without following it further.
func (s *space) named(m *module, n *ts.Node, hops int) entity {
	b := m.lookup(n)
	if b == nil {
		return entity{}
	}
	var e entity
	switch {
	case b.source != "":
		e = s.module(m, b.source)
	case b.value != nil:
		e = entity{m, b.value}
	case b.fn != nil:
		if given := s.passed[b.fn.Id()]; b.param < len(given) {
			e = given[b.param]
		}
	}
	for _, name := range b.path {
		e = s.member(e, name, hops+1)
	}
	return e
}

// member returns a member of an object, of a class or of a module.
func (s *space) member(e entity, name string, hops int) entity {
	if !e.known() || hops > maxHops {
		return entity{}
	}
	if e.node == nil {
		return s.export(e.mod, name, hops)
	}
	n := bare(e.node)
	switch n.Kind() {
	case "identifier", "shorthand_property_identifier":
		if v := e.mod.assigned[e.mod.text(n)+"."+name]; v != nil {
			return entity{e.mod, v}
		}
		return s.member(s.named(e.mod, n, hops), name, hops+1)
	case "new_expression":
		return s.member(entity{e.mod, n.ChildByFieldName("constructor")}, name, hops+1)
	case "this":
		return e.mod.classMember(classOf(n), name)
	case "class_declaration", "class":
		return e.mod.classMember(n, name)
	case "object":
		all, _ := e.mod.members(n)
		if i := slices.IndexFunc(all, func(m member) bool { return m.name == name }); i >= 0 {
			return entity{e.mod, all[i].value}
		}
	case "call_expression":
		return s.member(s.required(e.mod, n), name, hops+1)
	case "member_expression":
		return s.member(s.eval(entity{e.mod, n}, hops+1), name, hops+1)
	}
	return entity{}
}

// classOf returns the class that has a node inside, or nil.
func classOf(n *ts.Node) *ts.Node {
	for n != nil && n.Kind() != "class_declaration" && n.Kind() != "class" {
		n = n.Parent()
	}
	return n
}

// export returns what a module gives with a name.
func (s *space) export(m *module, name string, hops int) entity {
	if v := m.exports[name]; v != nil {
		return entity{m, v}
	}
	whole := m.exports["="]
	if whole != nil && name == "default" {
		return entity{m, whole}
	}
	if whole == nil {
		whole = m.exports["default"]
	}
	if whole == nil {
		return entity{}
	}
	return s.member(entity{m, whole}, name, hops+1)
}

// classMember returns the method of a class, written as one or as a function that it keeps.
func (m *module) classMember(class *ts.Node, name string) entity {
	if class == nil {
		return entity{}
	}
	for _, c := range named(class.ChildByFieldName("body")) {
		key := c.ChildByFieldName("name")
		if key == nil {
			key = c.ChildByFieldName("property")
		}
		if m.text(key) != name {
			continue
		}
		if c.Kind() == "method_definition" {
			return entity{m, c}
		}
		if v := c.ChildByFieldName("value"); v != nil {
			return entity{m, v}
		}
	}
	return entity{}
}

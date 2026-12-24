package springcode

import (
	"slices"
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// maxHops bounds the constants, classes and variables that lead to another one.
const maxHops = 8

// project is what the whole source says: its constants and the attributes of its classes.
type project struct {
	files     []*javaFile
	constants map[string]expr
	types     map[string]*javaType
}

// expr is an expression in its file and class.
type expr struct {
	file  *javaFile
	class string
	node  *ts.Node
}

// javaType has the attributes of a class or a record.
type javaType struct {
	fields []string
	parent string
}

func newProject(files []*javaFile) *project {
	p := &project{files: files, constants: map[string]expr{}, types: map[string]*javaType{}}
	for _, f := range files {
		walk(f.tree.RootNode(), func(n *ts.Node) bool {
			switch n.Kind() {
			case "class_declaration", "record_declaration":
				p.addType(f, n)
			case "field_declaration", "constant_declaration":
				p.addField(f, n)
			case kindBlock:
				return false
			}
			return true
		})
	}
	return p
}

func (p *project) typeOf(name string) *javaType {
	t := p.types[name]
	if t == nil {
		t = &javaType{}
		p.types[name] = t
	}
	return t
}

func (p *project) addType(f *javaFile, n *ts.Node) {
	t := p.typeOf(f.field(n, "name"))
	if super := named(n.ChildByFieldName("superclass")); len(super) == 1 {
		t.parent, _, _ = strings.Cut(f.text(super[0]), "<")
	}
	if n.Kind() == "record_declaration" {
		for _, param := range named(n.ChildByFieldName("parameters")) {
			t.fields = append(t.fields, f.field(param, "name"))
		}
	}
}

// addField records an attribute and, when its value never changes, the constant.
func (p *project) addField(f *javaFile, n *ts.Node) {
	owner := f.className(n)
	final := n.Kind() == "constant_declaration"
	if m := named(n); len(m) > 0 && m[0].Kind() == "modifiers" {
		final = final || slices.Contains(strings.Fields(f.text(m[0])), "final")
	}
	for _, d := range named(n) {
		if d.Kind() != "variable_declarator" {
			continue
		}
		name := f.field(d, "name")
		t := p.typeOf(owner)
		t.fields = append(t.fields, name)
		if v := d.ChildByFieldName("value"); v != nil && final {
			p.constants[owner+"."+name] = expr{file: f, class: owner, node: v}
		}
	}
}

// has reports whether a class of the project, or one that it extends, has an attribute.
func (p *project) has(class, field string) bool {
	for range maxHops {
		t, ok := p.types[class]
		if !ok {
			return false
		}
		if slices.Contains(t.fields, field) {
			return true
		}
		class = t.parent
	}
	return false
}

// constant finds the constant that a name or a Class.NAME stands for.
func (p *project) constant(e expr) (expr, bool) {
	name := e.file.text(e.node)
	owners := append([]string{e.class}, e.file.statics...)
	if e.node.Kind() == kindField {
		owner := e.file.field(e.node, "object")
		owners = []string{owner[strings.LastIndexByte(owner, '.')+1:]}
		name = e.file.field(e.node, "field")
	}
	for _, o := range owners {
		if c, ok := p.constants[o+"."+name]; ok {
			return c, true
		}
	}
	return expr{}, false
}

// texts are the strings of an expression: a literal, a constant, several joined with "+", or a list of them. ok is
// false when the code does not say all of them.
func (p *project) texts(e expr, hops int) ([]string, bool) {
	e.node = unparen(e.node)
	if e.node == nil || hops > maxHops {
		return nil, false
	}
	switch e.node.Kind() {
	case kindString:
		return literal(e.file.text(e.node))
	case kindIdentifier, kindField:
		c, ok := p.constant(e)
		if !ok {
			return nil, false
		}
		return p.texts(c, hops+1)
	case "binary_expression":
		return p.joined(e, hops)
	case kindArray, "element_value_array_initializer":
		return p.many(e, named(e.node), hops)
	case "array_creation_expression":
		e.node = e.node.ChildByFieldName("value")
		return p.texts(e, hops+1)
	case kindCall:
		if n := e.file.field(e.node, "name"); n == "of" || n == "asList" {
			return p.many(e, args(e.node), hops)
		}
	}
	return nil, false
}

func literal(source string) ([]string, bool) {
	s, err := strconv.Unquote(source)
	return []string{s}, err == nil
}

func (p *project) many(e expr, nodes []*ts.Node, hops int) ([]string, bool) {
	var out []string
	for _, n := range nodes {
		got, ok := p.texts(expr{file: e.file, class: e.class, node: n}, hops+1)
		if !ok {
			return nil, false
		}
		out = append(out, got...)
	}
	return out, true
}

func (p *project) joined(e expr, hops int) ([]string, bool) {
	if e.file.field(e.node, "operator") != "+" {
		return nil, false
	}
	left, ok1 := p.many(e, []*ts.Node{e.node.ChildByFieldName("left")}, hops)
	right, ok2 := p.many(e, []*ts.Node{e.node.ChildByFieldName("right")}, hops)
	if !ok1 || !ok2 || len(left) != 1 || len(right) != 1 {
		return nil, false
	}
	return []string{left[0] + right[0]}, true
}

package jscheck

import (
	"slices"
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// text is the source of a node.
func (m *module) text(n *ts.Node) string {
	if n == nil {
		return ""
	}
	return n.Utf8Text(m.file.Src)
}

func line(n *ts.Node) int { return int(n.StartPosition().Row) + 1 }

// named returns the named children of a node, without its comments.
func named(n *ts.Node) []*ts.Node {
	if n == nil {
		return nil
	}
	out := make([]*ts.Node, 0, n.NamedChildCount())
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); c.Kind() != "comment" {
			out = append(out, c)
		}
	}
	return out
}

// walk visits a node and everything inside it, in the order of the source.
func walk(n *ts.Node, visit func(*ts.Node)) {
	visit(n)
	for _, c := range named(n) {
		walk(c, visit)
	}
}

// bare drops what does not change the value of an expression: parentheses, await and the types of TypeScript.
func bare(n *ts.Node) *ts.Node {
	for n != nil {
		switch n.Kind() {
		case "parenthesized_expression", "await_expression", "as_expression", "satisfies_expression",
			"non_null_expression":
		default:
			return n
		}
		parts := named(n)
		if len(parts) == 0 {
			return n
		}
		n = parts[0]
	}
	return n
}

// functions are the kinds of a function with a body.
var functions = []string{"arrow_function", "function_expression", "function", "function_declaration",
	"method_definition", "generator_function", "generator_function_declaration"}

func isFunction(n *ts.Node) bool { return n != nil && slices.Contains(functions, n.Kind()) }

// params returns the patterns of the parameters of a function.
func params(fn *ts.Node) []*ts.Node {
	if one := fn.ChildByFieldName("parameter"); one != nil {
		return []*ts.Node{one}
	}
	out := named(fn.ChildByFieldName("parameters"))
	for i, p := range out {
		if pattern := p.ChildByFieldName("pattern"); pattern != nil { // the parameter of TypeScript, with its type
			out[i] = pattern
		}
	}
	return out
}

func args(call *ts.Node) []*ts.Node {
	list := call.ChildByFieldName("arguments")
	if list == nil || list.Kind() != "arguments" {
		return nil
	}
	return named(list)
}

// callee returns the object and the name of the function that a call uses; the object is nil for a plain name.
func (m *module) callee(call *ts.Node) (object *ts.Node, name string) {
	if call == nil || call.Kind() != "call_expression" {
		return nil, ""
	}
	switch f := bare(call.ChildByFieldName("function")); f.Kind() {
	case "identifier":
		return nil, m.text(f)
	case "member_expression":
		return bare(f.ChildByFieldName("object")), m.text(f.ChildByFieldName("property"))
	}
	return nil, ""
}

// literal returns a text without variables.
func (m *module) literal(n *ts.Node) (string, bool) {
	if n == nil || n.Kind() != "string" && n.Kind() != "template_string" {
		return "", false
	}
	for _, c := range named(n) {
		if c.Kind() == "template_substitution" {
			return "", false
		}
	}
	quoted := m.text(n)
	if n.Kind() == "string" && strings.Contains(quoted, `\`) {
		quoted = strings.NewReplacer(`\'`, `'`, `\"`, `"`, "\\\n", "", "\\\r\n", "").Replace(quoted)
	}
	return quoted[1 : len(quoted)-1], true
}

// member is one property of an object, by its name.
type member struct {
	name  string
	value *ts.Node
}

// members returns the properties of an object, and false when it takes others from somewhere else.
func (m *module) members(object *ts.Node) (out []member, whole bool) {
	whole = true
	for _, c := range named(object) {
		switch c.Kind() {
		case "pair":
			key := c.ChildByFieldName("key")
			name, quoted := m.literal(key)
			if !quoted {
				name = m.text(key)
			}
			out = append(out, member{name, c.ChildByFieldName("value")})
		case "shorthand_property_identifier":
			out = append(out, member{m.text(c), c})
		case "method_definition":
			out = append(out, member{m.text(c.ChildByFieldName("name")), c})
		default:
			whole = false
		}
	}
	return out, whole
}

// number returns the value of a number or of a constant that has one.
func (s *space) number(m *module, n *ts.Node) (int, bool) {
	e := s.eval(entity{m, bare(n)}, 0)
	if e.node == nil {
		return 0, false
	}
	negative := strings.TrimPrefix(e.mod.text(e.node), "-")
	v, err := strconv.Atoi(negative)
	if err == nil && negative != e.mod.text(e.node) {
		v = -v
	}
	return v, err == nil
}

// statements returns what a branch does: the statements of a block, or the only one that it has.
func statements(n *ts.Node) []*ts.Node {
	switch {
	case n == nil:
		return nil
	case n.Kind() == "else_clause":
		if parts := named(n); len(parts) == 1 {
			return statements(parts[0])
		}
		return nil
	case n.Kind() == "statement_block":
		return named(n)
	}
	return []*ts.Node{n}
}

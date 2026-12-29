package phpcheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// sent are the variables of PHP with what a form sends.
var sent = []string{"$_POST", "$_REQUEST", "$_GET"}

// cleaners matches the functions that return the same field, only cleaner.
var cleaners = regexp.MustCompile(`(?i)trim|escape|clean|sanit|strip|special_?chars|html_?entities|slashes|` +
	`str(to)?(lower|upper)|^uc(words|first)$|^test_?input$|^e$|^filter$|convert_case`)

// input returns the field that an expression holds, or "".
func (p *page) input(n *ts.Node) string {
	if n == nil {
		return ""
	}
	parts := named(n)
	switch n.Kind() {
	case "variable_name":
		return p.vars[p.variable(n)]
	case "subscript_expression":
		if len(parts) == 2 && slices.Contains(sent, p.text(parts[0])) {
			return literal(p.text(parts[1]))
		}
	case "parenthesized_expression", "error_suppression_expression", "argument":
		if len(parts) == 1 {
			return p.input(parts[0])
		}
	case "cast_expression":
		return p.input(n.ChildByFieldName("value"))
	case "conditional_expression": // isset($_POST['a']) ? $_POST['a'] : ''
		return p.input(n.ChildByFieldName("body"))
	case "binary_expression":
		if p.text(n.ChildByFieldName("operator")) == "??" {
			return p.input(n.ChildByFieldName("left"))
		}
	case "function_call_expression", "member_call_expression":
		if cleaners.MatchString(p.called(n)) {
			return p.only(args(n))
		}
	}
	return ""
}

// only returns the field of the arguments when one of them has it.
func (p *page) only(given []*ts.Node) string {
	found := ""
	for _, a := range given {
		if in := p.input(a); in != "" {
			if found != "" {
				return ""
			}
			found = in
		}
	}
	return found
}

// assign notes the field that a variable takes. One that changes, as a password that is hashed after its checks, keeps
// the first; one that holds two fields holds none.
func (p *page) assign(left, right *ts.Node) {
	if left == nil || left.Kind() != "variable_name" {
		return
	}
	name := p.variable(left)
	p.keepText(name, right)
	in := p.input(right)
	if in == "" {
		return
	}
	if before, ok := p.vars[name]; ok && before != in {
		in = ""
	}
	p.vars[name] = in
}

func (p *page) text(n *ts.Node) string {
	if n == nil {
		return ""
	}
	return n.Utf8Text(p.file.Src)
}

// called is the name of the function of a call, in lower case.
func (p *page) called(n *ts.Node) string {
	name := n.ChildByFieldName("function")
	if name == nil {
		name = n.ChildByFieldName("name")
	}
	return strings.ToLower(strings.TrimPrefix(p.text(name), "\\"))
}

func args(call *ts.Node) []*ts.Node { return named(call.ChildByFieldName("arguments")) }

func line(n *ts.Node) int { return int(n.StartPosition().Row) + 1 }

// interpolated matches a variable inside a text; the $ that ends a pattern is no variable.
var interpolated = regexp.MustCompile(`\$[A-Za-z_{]`)

// literal returns the content of a text without variables, or "".
func literal(quoted string) string {
	if len(quoted) < 2 || quoted[0] != '\'' && quoted[0] != '"' || quoted[len(quoted)-1] != quoted[0] {
		return ""
	}
	text := quoted[1 : len(quoted)-1]
	if quoted[0] == '"' && interpolated.MatchString(text) {
		return ""
	}
	return text
}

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

// unparen drops the parentheses around an expression.
func unparen(n *ts.Node) *ts.Node {
	for n != nil && n.Kind() == "parenthesized_expression" && len(named(n)) == 1 {
		n = named(n)[0]
	}
	return n
}

// walk visits a node and everything inside it, in the order of the source.
func walk(n *ts.Node, visit func(*ts.Node)) {
	visit(n)
	for _, c := range named(n) {
		walk(c, visit)
	}
}

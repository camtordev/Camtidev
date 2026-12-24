package springcode

import (
	"fmt"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
	java "github.com/tree-sitter/tree-sitter-java/bindings/go"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// Kinds of node of the Java grammar that several readers look for.
const (
	kindCall       = "method_invocation"
	kindMethod     = "method_declaration"
	kindIf         = "if_statement"
	kindIdentifier = "identifier"
	kindString     = "string_literal"
	kindLambda     = "lambda_expression"
	kindField      = "field_access"
	kindBlock      = "block"
	kindNew        = "object_creation_expression"
	kindArray      = "array_initializer"
)

// javaFile is a parsed file.
type javaFile struct {
	file *codefile.File
	tree *ts.Tree
	// statics are the classes of its static imports.
	statics []string
}

// parse parses the files; the ones with a syntax error are left out, since the extractor reports them.
func parse(files []*codefile.File) ([]*javaFile, error) {
	p := ts.NewParser()
	defer p.Close()
	if err := p.SetLanguage(ts.NewLanguage(java.Language())); err != nil {
		return nil, fmt.Errorf("springcode: set language: %w", err)
	}
	var out []*javaFile
	for _, f := range files {
		tree := p.Parse(f.Src, nil)
		if tree == nil {
			continue
		}
		if tree.RootNode().HasError() {
			tree.Close()
			continue
		}
		j := &javaFile{file: f, tree: tree}
		for _, n := range named(tree.RootNode()) {
			if text := j.text(n); n.Kind() == "import_declaration" && strings.HasPrefix(text, "import static ") {
				path := strings.Split(strings.TrimSuffix(strings.TrimPrefix(text, "import static "), ";"), ".")
				if len(path) > 1 {
					j.statics = append(j.statics, path[len(path)-2])
				}
			}
		}
		out = append(out, j)
	}
	return out, nil
}

func (j *javaFile) text(n *ts.Node) string {
	if n == nil {
		return ""
	}
	return n.Utf8Text(j.file.Src)
}

// field is the text of a field of a node, "" without it.
func (j *javaFile) field(n *ts.Node, name string) string { return j.text(n.ChildByFieldName(name)) }

func line(n *ts.Node) int { return int(n.StartPosition().Row) + 1 }

func (j *javaFile) evidence(n *ts.Node) model.Evidence { return j.file.Evidence(line(n)) }

// named returns the named children of a node, without its comments.
func named(n *ts.Node) []*ts.Node {
	if n == nil {
		return nil
	}
	out := make([]*ts.Node, 0, n.NamedChildCount())
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); !strings.HasSuffix(c.Kind(), "comment") {
			out = append(out, c)
		}
	}
	return out
}

// walk visits a node and what is inside it, in the order of the source; visit says whether to go inside.
func walk(n *ts.Node, visit func(*ts.Node) bool) {
	if n == nil || !visit(n) {
		return
	}
	for _, c := range named(n) {
		walk(c, visit)
	}
}

// each visits the nodes of a kind.
func each(n *ts.Node, kind string, visit func(*ts.Node)) {
	walk(n, func(c *ts.Node) bool {
		if c.Kind() == kind {
			visit(c)
		}
		return true
	})
}

// args are the arguments of a call.
func args(call *ts.Node) []*ts.Node { return named(call.ChildByFieldName("arguments")) }

// unparen drops the parentheses around an expression.
func unparen(n *ts.Node) *ts.Node {
	for n != nil && n.Kind() == "parenthesized_expression" && n.NamedChildCount() > 0 {
		n = named(n)[0]
	}
	return n
}

// class is the closest type around a node, or nil.
func class(n *ts.Node) *ts.Node {
	for n = n.Parent(); n != nil; n = n.Parent() {
		switch n.Kind() {
		case "class_declaration", "interface_declaration", "record_declaration", "enum_declaration":
			return n
		}
	}
	return nil
}

// className is the name of the closest type around a node.
func (j *javaFile) className(n *ts.Node) string {
	if c := class(n); c != nil {
		return j.field(c, "name")
	}
	return ""
}

// annotation is one annotation of a declaration.
type annotation struct {
	name string
	node *ts.Node
}

// annotations are the ones written on a declaration, with the short name of each.
func (j *javaFile) annotations(decl *ts.Node) []annotation {
	var out []annotation
	for _, m := range named(decl) {
		if m.Kind() != "modifiers" {
			continue
		}
		for _, a := range named(m) {
			if a.Kind() == "annotation" || a.Kind() == "marker_annotation" {
				name := j.field(a, "name")
				out = append(out, annotation{name: name[strings.LastIndexByte(name, '.')+1:], node: a})
			}
		}
	}
	return out
}

// argument is the value of an argument of an annotation: the one with the name or, for "value", the only one.
func (j *javaFile) argument(a annotation, name string) *ts.Node {
	for _, x := range args(a.node) {
		if x.Kind() != "element_value_pair" {
			if name == "value" {
				return x
			}
			continue
		}
		if j.field(x, "key") == name {
			return x.ChildByFieldName("value")
		}
	}
	return nil
}

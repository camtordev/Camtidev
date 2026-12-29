package phpcheck

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
	php "github.com/tree-sitter/tree-sitter-php/bindings/go"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// webRoots are the folders whose files the server gives without the name of the folder.
var webRoots = []string{"public", "public_html", "htdocs", "www", "web", "webroot"}

// Scan returns the rules of the forms that the pages of component get, a path relative to dir, the root of the project,
// each page joined to its rules, and the routes of its pages. It never writes to dir.
func Scan(ctx context.Context, dir, component string) ([]model.Claim, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(component)), func(name string) bool {
		return strings.HasSuffix(name, ".php")
	})
	if err != nil {
		return nil, err
	}
	p := ts.NewParser()
	defer p.Close()
	if err := p.SetLanguage(ts.NewLanguage(php.LanguagePHP())); err != nil {
		return nil, fmt.Errorf("phpcheck: set language: %w", err)
	}
	l, roots := newLibrary(), make([]*ts.Node, len(files))
	for i, f := range files {
		tree := p.Parse(f.Src, nil)
		if tree == nil {
			continue
		}
		defer tree.Close() // a page uses the functions of the others
		roots[i] = tree.RootNode()
		l.add(f, roots[i])
	}
	var claims []model.Claim
	for i, f := range files {
		if roots[i] != nil {
			claims = append(claims, read(f, roots[i], l).claims(routeOf(f.Rel, component))...)
		}
	}
	return append(claims, pages(files, l, component)...), nil
}

// routeOf returns the address of a page.
func routeOf(rel, component string) string {
	if component != "." {
		rel = strings.TrimPrefix(rel, component+"/")
	}
	if first, rest, ok := strings.Cut(rel, "/"); ok && slices.Contains(webRoots, first) {
		rel = rest
	}
	return "/" + path.Clean(rel)
}

// rule is one check on a field.
type rule struct {
	field string
	kind  model.RuleKind
	value string
	line  int
	// file is where the check is: the page or a file with its functions.
	file *codefile.File
}

// page is what one script says about the fields that it gets.
type page struct {
	file *codefile.File
	// vars are the fields that each variable holds, by its scope and its name; "" for one that holds several.
	vars map[variable]string
	// held are the variables that only ever hold one text, as the pattern that several fields must follow.
	held   map[variable]string
	scopes []scope
	// library are the functions of the project, for a page, and inFunction says that this is the code of one of them.
	// shared are its parameters by reference.
	library    *library
	inFunction bool
	shared     []string
	rules      []rule
}

func read(f *codefile.File, root *ts.Node, l *library) *page {
	p := &page{file: f, library: l, vars: map[variable]string{},
		held: map[variable]string{}, scopes: scopesOf(f, root)}
	walk(root, func(n *ts.Node) {
		if n.Kind() == "assignment_expression" {
			p.assign(n.ChildByFieldName("left"), n.ChildByFieldName("right"))
		}
	})
	walk(root, func(n *ts.Node) {
		switch n.Kind() {
		case "if_statement", "else_if_clause":
			p.condition(n)
		case "function_call_expression":
			p.helped(n)
		}
	})
	p.listed(root)
	return p
}

// claims returns the rules of the page and what joins them to its address. The rules that contradict each other, of two
// forms that the same script gets, are left out.
func (p *page) claims(route string) []model.Claim {
	scope := strings.ReplaceAll(strings.TrimPrefix(route, "/"), ".", "_")
	var out []model.Claim
	for i, r := range p.rules {
		same := func(o rule) bool { return o.field == r.field && o.kind == r.kind }
		if slices.ContainsFunc(p.rules, func(o rule) bool { return same(o) && o.value != r.value }) ||
			slices.ContainsFunc(p.rules[:i], same) {
			continue
		}
		out = append(out, claim("field:"+scope+"."+r.field, "rule:"+string(r.kind), r.value, r))
	}
	if len(out) > 0 {
		out = append(out, claim("route:POST "+route, "route.form", scope, p.rules[0]))
	}
	return out
}

func claim(subject, predicate, value string, at rule) model.Claim {
	return model.Claim{Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginStatic,
		Evidence: []model.Evidence{at.file.Evidence(at.line)}}
}

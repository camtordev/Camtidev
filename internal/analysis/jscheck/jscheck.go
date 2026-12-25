package jscheck

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
	js "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// notServer matches the files that the server does not run: the ones of the browser, the tests and the compressed ones.
var notServer = regexp.MustCompile(`(^|/)(public|static|coverage|tests?|__tests__|spec|e2e|cypress)/|` +
	`\.(test|spec|min|d)\.\w+$`)

// Scan returns the rules of the forms that the routes of component get, a path relative to dir, the root of the
// project, and what joins each route to them. A route has the address of its own file: who calls adds the one where
// the file is mounted. It never writes to dir.
func Scan(ctx context.Context, dir, component string) ([]model.Claim, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(component)), func(name string) bool {
		return slices.Contains([]string{".js", ".mjs", ".cjs", ".ts"}, path.Ext(name))
	})
	if err != nil {
		return nil, err
	}
	p := ts.NewParser()
	defer p.Close()
	s := &space{modules: map[string]*module{}}
	for _, f := range files {
		if notServer.MatchString(f.Rel) {
			continue
		}
		if err := p.SetLanguage(language(f.Rel)); err != nil {
			return nil, fmt.Errorf("jscheck: set language: %w", err)
		}
		tree := p.Parse(f.Src, nil)
		if tree == nil {
			continue
		}
		defer tree.Close() // the values of a file are followed to the others
		s.modules[f.Rel] = newModule(f, tree.RootNode())
		s.order = append(s.order, f.Rel)
	}
	s.link()
	var claims []model.Claim
	for _, rel := range s.order {
		for _, r := range s.routes(s.modules[rel]) {
			claims = append(claims, s.claims(r)...)
		}
	}
	return claims, nil
}

func language(rel string) *ts.Language {
	if path.Ext(rel) == ".ts" {
		return ts.NewLanguage(typescript.LanguageTypescript())
	}
	return ts.NewLanguage(js.Language())
}

// route is one address with its handlers.
type route struct {
	mod      *module
	method   string
	uri      string
	line     int
	handlers []entity
}

// routes returns the routes of a file that get a form: router.post('/x', check, handler) and
// router.route('/x').post(handler).
func (s *space) routes(m *module) []route {
	var out []route
	walk(m.root, func(n *ts.Node) {
		on, name := m.callee(n)
		if on == nil || !slices.Contains([]string{"post", "put", "patch"}, name) {
			return
		}
		given := args(n)
		at, uri, ok := m.address(on, given)
		if !ok {
			return
		}
		if at.Id() == first(given).Id() {
			given = given[1:]
		}
		r := route{mod: m, method: strings.ToUpper(name), uri: uri, line: line(at)}
		for _, h := range given {
			r.handlers = append(r.handlers, s.handlers(entity{m, h}, 0)...)
		}
		out = append(out, r)
	})
	return out
}

// address returns the path of a route, written in the call or in the .route() before it.
func (m *module) address(on *ts.Node, given []*ts.Node) (at *ts.Node, uri string, ok bool) {
	if len(given) == 0 {
		return nil, "", false
	}
	if uri, ok = m.literal(given[0]); ok {
		return given[0], uri, len(given) > 1 && (uri == "" || uri[0] == '/')
	}
	for on != nil && on.Kind() == "call_expression" {
		before, name := m.callee(on)
		if list := args(on); name == "route" && len(list) == 1 {
			uri, ok = m.literal(list[0])
			return list[0], uri, ok
		}
		on = before
	}
	return nil, "", false
}

// handlers returns the functions of an argument of a route: one, a list of them, or one given to a function that
// catches its errors.
func (s *space) handlers(e entity, hops int) []entity {
	if e = s.eval(e, 0); !e.known() || e.node == nil || hops > maxDepth {
		return nil
	}
	if isFunction(e.node) {
		return []entity{e}
	}
	var out []entity
	if at := s.authenticated(e.mod, e.node); at.known() {
		return []entity{at}
	}
	switch e.node.Kind() {
	case "array":
		for _, h := range named(e.node) {
			out = append(out, s.handlers(entity{e.mod, h}, hops+1)...)
		}
	case "call_expression":
		return s.called(e, hops)
	}
	return out
}

// called returns the handlers that a call leaves in a route: a chain of rules, the ones of a function that returns
// them, or the ones given to a function that puts something around them.
func (s *space) called(e entity, hops int) []entity {
	if s.validated(e.mod, e.node) {
		return []entity{e}
	}
	if out := s.listed(e.mod, e.node, hops); len(out) > 0 {
		return out
	}
	given := args(e.node)
	if len(given) != 1 {
		return nil
	}
	return slices.DeleteFunc(s.handlers(entity{e.mod, given[0]}, hops+1), func(h entity) bool {
		n := len(params(h.node))
		return isFunction(h.node) && n != 2 && n != 3
	})
}

// claims returns the rules of a route and what joins them to its address. The rules that contradict each other are left
// out.
func (s *space) claims(at route) []model.Claim {
	r := &reader{space: s, uri: at.uri}
	for _, h := range at.handlers {
		r.handler(h)
	}
	scope := strings.TrimSuffix(at.mod.file.Rel, path.Ext(at.mod.file.Rel)) + ":" + digits(at.line) + ":" + at.method +
		at.uri
	scope = strings.NewReplacer(".", "_", " ", "_").Replace(scope)
	r.rules = r.clear()
	var out []model.Claim
	for i, x := range r.rules {
		same := func(o rule) bool { return o.field == x.field && o.kind == x.kind }
		if slices.ContainsFunc(r.rules, func(o rule) bool { return same(o) && o.value != x.value }) ||
			slices.ContainsFunc(r.rules[:i], same) {
			continue
		}
		out = append(out, claim(x.mod, x.line, "field:"+scope+"."+x.field, "rule:"+string(x.kind), x.value))
	}
	if len(out) > 0 {
		out = append(out, claim(at.mod, at.line, "route:"+at.method+" "+at.uri, "route.form", scope))
	}
	return out
}

func claim(m *module, line int, subject, predicate, value string) model.Claim {
	return model.Claim{Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginStatic,
		Evidence: []model.Evidence{m.file.Evidence(line)}}
}

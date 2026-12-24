package springcode

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

var (
	// finder and tester are the methods of a repository that look for a record by one attribute: findByEmail gives it,
	// existsByEmail says whether it is there and countByEmail how many.
	finder = regexp.MustCompile(`^(?:find|get|read|query|search|load|fetch)[A-Z]?\w*?By([A-Z]\w*)$`)
	tester = regexp.MustCompile(`^exists?[A-Z]?\w*?By([A-Z]\w*)$`)
	count  = regexp.MustCompile(`^count\w*?By([A-Z]\w*)$`)
	// several are the names with more than one attribute.
	several = regexp.MustCompile(`[a-z](And|Or)[A-Z]`)
)

// byOne reports whether a name looks for a record by exactly one attribute.
func byOne(pattern *regexp.Regexp, name string) bool {
	m := pattern.FindStringSubmatch(name)
	return m != nil && !several.MatchString(m[1])
}

// lookup is a search for a record with a value of the visitor.
type lookup struct {
	in input
	// record is the variable that keeps what it found, or "".
	record string
}

// unique reads a condition on a record that already has the value of a field and that makes the method refuse it, as
// in if (repository.findByEmail(user.getEmail()) != null) { return error; }.
func (m *method) unique(s *ts.Node, helpers map[string]bool, out *claimSet) {
	then, other := s.ChildByFieldName("consequence"), s.ChildByFieldName("alternative")
	condition := s.ChildByFieldName("condition")
	for _, c := range m.decisive(condition, m.isAnother) {
		l, found, ok := m.exists(c, helpers)
		if !ok {
			continue
		}
		branch := then
		if !found {
			branch = other
		}
		if m.rejects(branch, l.record) {
			m.claim(l.in, model.RuleUnique, "", c, out)
		}
	}
}

var (
	anyID     = regexp.MustCompile(`(?i)\b(get)?\w*id\b(\(\))?`)
	different = regexp.MustCompile(`^!\s*[\w.()]+\.equals\(|^!\s*Objects\.equals\(|!=`)
)

// isAnother reports whether a condition only leaves out the record being edited, by its id or by the value that it
// already has, or says that a value is there.
func (m *method) isAnother(n *ts.Node) bool {
	if m.isPresent(n) {
		return true
	}
	text := m.file.text(n)
	if !different.MatchString(text) {
		return false
	}
	if anyID.MatchString(text) {
		return true
	}
	last := func(n *ts.Node) string {
		if n != nil && n.Kind() == kindCall {
			return property(m.file.field(n, "name"))
		}
		return ""
	}
	c, _ := m.negated(n)
	if c.Kind() != kindCall {
		return false
	}
	given := args(c)
	return len(given) == 1 && last(given[0]) != "" && last(given[0]) == last(c.ChildByFieldName("object"))
}

// exists reads a condition on the result of a search; found is whether it holds when there is a record.
func (m *method) exists(n *ts.Node, helpers map[string]bool) (l lookup, found, ok bool) {
	n, not := m.negated(n)
	switch n.Kind() {
	case kindIdentifier: // boolean taken = repository.existsByEmail(...)
		value := m.values[m.file.text(n)]
		if value == nil || value.Kind() == kindIdentifier {
			return l, false, false
		}
		l, found, ok = m.exists(value, helpers)
	case kindCall:
		l, found, ok = m.existsCall(n, helpers)
	case "binary_expression":
		l, found, ok = m.existsComparison(n)
	}
	return l, found != not, ok
}

func (m *method) existsCall(n *ts.Node, helpers map[string]bool) (l lookup, found, ok bool) {
	name, given := m.file.field(n, "name"), args(n)
	switch {
	case len(given) == 1 && (byOne(tester, name) || helpers[name]):
		l.in, ok = m.input(given[0], 0)
		return l, true, ok
	case len(given) == 0 && (name == "isPresent" || name == "isEmpty"):
		l, ok = m.search(n.ChildByFieldName("object"))
		return l, name == "isPresent", ok
	case len(given) == 1 && (name == "nonNull" || name == "isNull"):
		l, ok = m.search(given[0])
		return l, name == "nonNull", ok
	}
	return l, false, false
}

func (m *method) existsComparison(n *ts.Node) (l lookup, found, ok bool) {
	left, right := unparen(n.ChildByFieldName("left")), m.file.field(n, "right")
	op := m.file.field(n, "operator")
	switch {
	case right == "null" && (op == "!=" || op == "=="):
		l, ok = m.search(left)
		return l, op == "!=", ok
	case right == "0" && (op == ">" || op == "!=" || op == "=="):
		if left.Kind() == kindCall && byOne(count, m.file.field(left, "name")) && len(args(left)) == 1 {
			l.in, ok = m.input(args(left)[0], 0)
			return l, op != "==", ok
		}
	}
	return l, false, false
}

// search reads the expression that looks for the record, directly or through a variable.
func (m *method) search(n *ts.Node) (l lookup, ok bool) {
	n = unparen(n)
	if n == nil {
		return l, false
	}
	if n.Kind() == kindIdentifier {
		l.record = m.file.text(n)
		n = unparen(m.values[l.record])
	}
	for n != nil && n.Kind() == kindCall && m.file.field(n, "name") == "orElse" {
		n = n.ChildByFieldName("object")
	}
	if n == nil || n.Kind() != kindCall || !byOne(finder, m.file.field(n, "name")) || len(args(n)) != 1 {
		return l, false
	}
	l.in, ok = m.input(args(n)[0], 0)
	return l, ok
}

// uniqueLambda reads repository.findByEmail(user.getEmail()).ifPresent(u -> { throw ...; }).
func (m *method) uniqueLambda(c *ts.Node, out *claimSet) {
	given := args(c)
	if m.file.field(c, "name") != "ifPresent" || len(given) != 1 || given[0].Kind() != kindLambda {
		return
	}
	l, ok := m.search(c.ChildByFieldName("object"))
	refuses := slices.ContainsFunc(statements(given[0].ChildByFieldName("body")), func(s *ts.Node) bool {
		return s.Kind() == "throw_statement"
	})
	if ok && refuses {
		m.claim(l.in, model.RuleUnique, "", c, out)
	}
}

// helpers are the methods of the project that only say whether a record has the value of their parameter, such as
// boolean emailExists(String email) { return repository.findByEmail(email) != null; }. A name with another method
// that does something else is left out.
func (p *project) helpers() map[string]bool {
	is := map[string]bool{}
	for _, f := range p.files {
		each(f.tree.RootNode(), kindMethod, func(n *ts.Node) {
			body, params := n.ChildByFieldName("body"), named(n.ChildByFieldName("parameters"))
			if body == nil || !strings.EqualFold(f.field(n, "type"), "boolean") {
				return // the declaration of an interface says nothing
			}
			name := f.field(n, "name")
			before, known := is[name]
			is[name] = p.isHelper(f, n, params, named(body)) && (before || !known)
		})
	}
	return is
}

func (p *project) isHelper(f *javaFile, n *ts.Node, params, body []*ts.Node) bool {
	if len(params) != 1 || len(body) != 1 || body[0].Kind() != "return_statement" || len(named(body[0])) != 1 {
		return false
	}
	m := &method{p: p, file: f, node: n, values: map[string]*ts.Node{}}
	param := f.field(params[0], "name")
	m.params = map[string]input{param: {name: param}}
	_, found, ok := m.exists(named(body[0])[0], nil)
	return ok && found
}

package springcode

import (
	"regexp"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// checks returns the rules that the methods of the project check by hand, as claims on the fields of the form.
func (p *project) checks() []model.Claim {
	var out claimSet
	helpers := p.helpers()
	for _, f := range p.files {
		each(f.tree.RootNode(), kindMethod, func(n *ts.Node) {
			m := p.method(f, n)
			body := n.ChildByFieldName("body")
			each(body, kindIf, func(s *ts.Node) {
				m.confirmation(s, &out)
				m.unique(s, helpers, &out)
			})
			each(body, kindCall, func(c *ts.Node) { m.uniqueLambda(c, &out) })
		})
	}
	return out.sorted()
}

func (m *method) claim(in input, kind model.RuleKind, value string, at *ts.Node, out *claimSet) {
	out.add("field:"+in.scope+"."+in.name, "rule:"+string(kind), value, m.file.evidence(at))
}

// confirmation reads a condition on two fields that must be equal, one of them the confirmation of the other, as in
// if (!user.getPassword().equals(user.getPassword2())) { return error; }.
func (m *method) confirmation(s *ts.Node, out *claimSet) {
	then, other := s.ChildByFieldName("consequence"), s.ChildByFieldName("alternative")
	for _, c := range m.decisive(s.ChildByFieldName("condition"), m.isPresent) {
		a, b, equal, ok := m.comparison(c)
		if !ok || a.scope != b.scope {
			continue
		}
		if equal && other == nil || !equal && !m.stops(then) {
			continue
		}
		switch {
		case confirms(b.name, a.name):
			m.claim(b, model.RuleCustom, "equalTo:"+a.name, c, out)
		case confirms(a.name, b.name):
			m.claim(a, model.RuleCustom, "equalTo:"+b.name, c, out)
		}
	}
}

// comparison returns the two inputs that a condition compares, and whether it holds when they are equal.
func (m *method) comparison(n *ts.Node) (a, b input, equal, ok bool) {
	n, not := m.negated(n)
	var left, right *ts.Node
	equal = !not
	switch n.Kind() {
	case kindCall:
		if name := m.file.field(n, "name"); name != "equals" && name != "contentEquals" {
			return a, b, false, false
		}
		given := args(n)
		switch {
		case len(given) == 1:
			left, right = n.ChildByFieldName("object"), given[0]
		case len(given) == 2: // Objects.equals(a, b), StringUtils.equals(a, b)
			left, right = given[0], given[1]
		}
	case "binary_expression":
		op := m.file.field(n, "operator")
		if op != "==" && op != "!=" {
			return a, b, false, false
		}
		equal = equal == (op == "==")
		left, right = n.ChildByFieldName("left"), n.ChildByFieldName("right")
	}
	a, ok1 := m.input(left, 0)
	b, ok2 := m.input(right, 0)
	return a, b, equal, ok1 && ok2
}

var confirmWord = regexp.MustCompile(`(?i)confirm(ation|ed)?|repeat(ed)?|re_?type(d)?|re_?enter(ed)?|again|` +
	`verif(y|ication)|matching`)

// confirms reports whether a field, by its name, asks again for another one: confirmPassword, passwordConfirmation,
// password2 or rePassword for password; confirmPassword for newPassword.
func confirms(name, of string) bool {
	name, of = strings.ToLower(strings.ReplaceAll(name, "_", "")), strings.ToLower(strings.ReplaceAll(of, "_", ""))
	if confirmWord.MatchString(of) {
		return false
	}
	if confirmWord.MatchString(name) {
		rest := confirmWord.ReplaceAllString(name, "")
		return strings.HasSuffix(of, rest) || strings.HasPrefix(rest, of) || strings.HasPrefix(of, rest)
	}
	return name == strings.TrimSuffix(of, "1")+"2" || name == "re"+of
}

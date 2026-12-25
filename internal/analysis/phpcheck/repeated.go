package phpcheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// repeated reads a comparison of a field with the one that repeats it, and reports whether n is one.
func (p *page) repeated(n *ts.Node, good bool) bool {
	if n = unparen(n); n == nil || n.Kind() != "binary_expression" {
		return false
	}
	op := p.text(n.ChildByFieldName("operator"))
	a, b := p.input(n.ChildByFieldName("left")), p.input(n.ChildByFieldName("right"))
	equal := op == "==" || op == "==="
	if a == "" || b == "" || a == b || !equal && op != "!=" && op != "!==" {
		return false
	}
	if equal == good {
		switch {
		case repeats(b, a):
			p.add(b, model.RuleCustom, "equalTo:"+a, n)
		case repeats(a, b):
			p.add(a, model.RuleCustom, "equalTo:"+b, n)
		}
	}
	return true
}

var repeatWord = regexp.MustCompile(`confirm(ation|ed)?|^conf|^con|^c|repeat(ed)?|^rep|re_?type(d)?|^re|again|verify|` +
	`[12]$|_2$`)

// repeats reports whether a field, by its name, asks again for another one: password2, cpass, confirm_password or
// repassword for password, and npass1 for npass.
func repeats(name, of string) bool {
	name, of = strings.ToLower(name), strings.ToLower(of)
	rest := strings.Trim(strings.Replace(name, repeatWord.FindString(name), "", 1), "_-")
	base := strings.TrimSuffix(strings.Trim(of, "_-"), "1")
	return rest != name && rest != "" && (strings.HasPrefix(base, rest) || strings.HasSuffix(base, rest))
}

// listed reads the required fields that a script names in a list for a function of its own:
// $req_fields = array('name', 'email'); validate_fields($req_fields).
func (p *page) listed(root *ts.Node) {
	lists := map[string][]string{}
	walk(root, func(n *ts.Node) {
		switch n.Kind() {
		case "assignment_expression":
			if name := p.text(n.ChildByFieldName("left")); requiredList.MatchString(name) {
				lists[name] = p.texts(n.ChildByFieldName("right"))
			}
		case "function_call_expression", "member_call_expression":
			if !validator.MatchString(p.called(n)) {
				return
			}
			for _, a := range args(n) {
				for _, field := range lists[p.text(a)] {
					p.add(field, model.RuleRequired, "", n)
				}
			}
		}
	})
}

var (
	requiredList = regexp.MustCompile(`^\$\w*(?i:req(?:uired)?)(?:_|[A-Z]|(?i:fields?)|$)`)
	validator    = regexp.MustCompile(`(?i)valid|check|required|presence`)
	fieldName    = regexp.MustCompile(`^[A-Za-z][\w-]*$`)
)

// texts returns the elements of a list where all of them are the name of a field.
func (p *page) texts(n *ts.Node) []string {
	if n == nil || n.Kind() != "array_creation_expression" {
		return nil
	}
	var out []string
	for _, e := range named(n) {
		out = append(out, literal(p.text(e)))
	}
	if slices.ContainsFunc(out, func(name string) bool { return !fieldName.MatchString(name) }) {
		return nil
	}
	return out
}

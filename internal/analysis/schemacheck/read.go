package schemacheck

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

// reader finds the schemas of a file.
type reader struct {
	file    *codefile.File
	library string
	// taken are the names that the file takes from the library: import { object, string } from "yup".
	taken  []string
	scopes []string
	claims []model.Claim
}

// link is one call of a chain: string(), min(6, "...").
type link struct {
	name string
	args []*ts.Node
	line int
}

func (r *reader) text(n *ts.Node) string { return n.Utf8Text(r.file.Src) }

// read looks for the objects of the library in n and what is inside.
func (r *reader) read(n *ts.Node) {
	if n.Kind() == "call_expression" {
		links := r.chain(n)
		if i := slices.IndexFunc(links, func(l link) bool { return fields(l) != nil }); i >= 0 {
			r.object(n, fields(links[i]), links)
			return
		}
	}
	for i := range n.NamedChildCount() {
		r.read(n.NamedChild(i))
	}
}

// fields returns the object with the fields of object({...}) or shape({...}), or nil.
func fields(l link) *ts.Node {
	if !slices.Contains([]string{"object", "shape", "strictObject", "keys"}, l.name) || len(l.args) == 0 ||
		l.args[0].Kind() != "object" {
		return nil
	}
	return l.args[0]
}

// chain returns the calls of an expression that starts in the library, in order, or nil.
func (r *reader) chain(n *ts.Node) []link {
	var out []link
	for n != nil && n.Kind() == "call_expression" {
		fn := n.ChildByFieldName("function")
		if fn == nil || fn.Kind() == "identifier" && !slices.Contains(r.taken, r.text(fn)) {
			return nil
		}
		name := fn
		if fn.Kind() == "member_expression" {
			name = fn.ChildByFieldName("property")
		} else if fn.Kind() != "identifier" {
			return nil
		}
		l := link{name: r.text(name), line: int(name.StartPosition().Row) + 1}
		l.args = arguments(n)
		out = append([]link{l}, out...)
		if fn == name {
			return out
		}
		n = fn.ChildByFieldName("object")
		// z.coerce.number() and z.string().email have a name in the middle
		if n != nil && n.Kind() == "member_expression" && r.text(n) == r.library+".coerce" {
			return append([]link{{name: "coerce"}}, out...)
		}
	}
	if n == nil || r.library == "" || r.text(n) != r.library {
		return nil
	}
	return out
}

func arguments(call *ts.Node) []*ts.Node {
	var out []*ts.Node
	if args := call.ChildByFieldName("arguments"); args != nil {
		for i := range args.NamedChildCount() {
			if a := args.NamedChild(i); a.Kind() != "comment" {
				out = append(out, a)
			}
		}
	}
	return out
}

// object adds the rules of each field of a schema.
func (r *reader) object(n, object *ts.Node, links []link) {
	scope := r.scope(n)
	if slices.Contains(r.scopes, scope) {
		return
	}
	r.scopes = append(r.scopes, scope)
	for i := range object.NamedChildCount() {
		pair := object.NamedChild(i)
		if pair.Kind() != "pair" {
			continue
		}
		name := strings.Trim(r.text(pair.ChildByFieldName("key")), "'\"`")
		chain := r.chain(pair.ChildByFieldName("value"))
		if len(chain) == 0 || strings.ContainsAny(name, ". []") || fields(chain[0]) != nil {
			continue
		}
		subject := "field:" + scope + "." + name
		r.claim(subject, "field", kindOf(chain), chain[0].line)
		for _, found := range r.rules(chain) {
			r.claim(subject, "rule:"+string(found.kind), found.value, found.line)
		}
	}
	r.repeated(scope, links)
}

// scope names a schema as the variable that has it or, without one, as its file.
func (r *reader) scope(n *ts.Node) string {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == "variable_declarator" {
			if name := p.ChildByFieldName("name"); name != nil && name.Kind() == "identifier" {
				return r.text(name)
			}
		}
	}
	name, _, _ := strings.Cut(path.Base(r.file.Rel), ".")
	return name
}

func (r *reader) claim(subject, predicate, value string, line int) {
	r.claims = append(r.claims, model.Claim{Subject: subject, Predicate: predicate, Value: value,
		Origin: model.OriginStatic, Evidence: []model.Evidence{r.file.Evidence(max(line, 1))}})
}

// sameFields matches the check of a whole schema of zod that a field repeats another one:
// refine((data) => data.password === data.confirm, { path: ["confirm"] }).
var sameFields = regexp.MustCompile(`=>\s*\(?\s*\w+\.(\w+)\s*={2,3}\s*\w+\.(\w+)`)

// repeated adds the rule of a field that has to repeat another one, when the schema says it as a whole.
func (r *reader) repeated(scope string, links []link) {
	for _, l := range links {
		if l.name != "refine" || len(l.args) < 2 {
			continue
		}
		m := sameFields.FindStringSubmatch(r.text(l.args[0]))
		if m == nil || m[1] == m[2] {
			continue
		}
		field, other := m[2], m[1]
		if where := r.text(l.args[1]); strings.Contains(where, strconv.Quote(m[1])) ||
			strings.Contains(where, "'"+m[1]+"'") {
			field, other = m[1], m[2]
		}
		r.claim("field:"+scope+"."+field, "rule:"+string(model.RuleCustom), "equalTo:"+other, l.line)
	}
}

package schemacheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// rule is what one call of a chain asks of a field.
type rule struct {
	kind  model.RuleKind
	value string
	line  int
}

// kinds are the types of the libraries as the ones of the inputs of a page.
var kinds = map[string]string{"number": "number", "boolean": "checkbox", "bool": "checkbox", "date": "date",
	"email": "email"}

// kindOf returns the type of a field.
func kindOf(chain []link) string {
	for _, l := range chain {
		if k, ok := kinds[l.name]; ok {
			return k
		}
	}
	return "text"
}

var (
	numeral = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	quoted  = regexp.MustCompile(`^(['"])([^'"\\]*)['"]$`)
	regex   = regexp.MustCompile(`(?s)^/(.+)/[a-z]*$`)
	// refersTo matches ref("password") of yup and Joi.
	refersTo = regexp.MustCompile(`\bref\(\s*['"](\w+)['"]\s*\)`)
	// leavesOut are the calls of zod that let a field be missing.
	leavesOut = []string{"optional", "nullable", "nullish", "default", "catch"}
	// texts are the calls that only a text with something in it passes.
	texts = []string{"email", "url", "uuid", "cuid", "nonempty", "regex", "datetime"}
)

// rules returns what a chain asks of its field.
func (r *reader) rules(chain []link) []rule {
	number := slices.ContainsFunc(chain, func(l link) bool { return l.name == "number" })
	text := slices.ContainsFunc(chain, func(l link) bool { return l.name == "string" || l.name == "email" })
	var out []rule
	for _, l := range chain {
		if found, ok := r.rule(l, number, text); ok {
			out = append(out, found...)
		}
	}
	if r.needsValue(chain, text) {
		out = append([]rule{{model.RuleRequired, "", chain[0].line}}, out...)
	}
	return out
}

// needsValue reports whether a form cannot leave the field empty. In yup and Joi the field says it. In zod every field
// is needed unless it says otherwise, but an empty text is a text: only one that has to hold something is.
func (r *reader) needsValue(chain []link, text bool) bool {
	has := func(names ...string) bool {
		return slices.ContainsFunc(chain, func(l link) bool { return slices.Contains(names, l.name) })
	}
	if has("required") {
		return true
	}
	if r.library != "z" || has(leavesOut...) {
		return false
	}
	return has("enum") || text && (has(texts...) || slices.ContainsFunc(chain, func(l link) bool {
		return l.name == "min" && r.numeral(l) != "" && r.numeral(l) != "0"
	}))
}

// rule returns what one call asks.
func (r *reader) rule(l link, number, text bool) ([]rule, bool) {
	one := func(k model.RuleKind, v string) ([]rule, bool) { return []rule{{k, v, l.line}}, true }
	n := r.numeral(l)
	switch l.name {
	case "email":
		return one(model.RuleEmail, "")
	case "url", "uri":
		return one(model.RuleCustom, "url")
	case "min", "gte", "max", "lte", "length":
		return limits(l, n, number, text)
	case "nonnegative":
		return one(model.RuleMin, "0")
	case "matches", "regex", "pattern":
		if len(l.args) > 0 {
			if m := regex.FindStringSubmatch(r.text(l.args[0])); m != nil {
				return one(model.RulePattern, m[1])
			}
		}
	case "oneOf", "valid", "enum":
		if len(l.args) == 0 {
			return nil, false
		}
		if m := refersTo.FindStringSubmatch(r.text(l.args[0])); m != nil {
			return one(model.RuleCustom, "equalTo:"+m[1])
		}
		if values := r.values(l.args); len(values) > 0 {
			return one(model.RuleEnum, strings.Join(values, ","))
		}
	}
	return nil, false
}

// limits returns the limit of a number or of the length of a text; the one of a list or a date is not of its field.
func limits(l link, n string, number, text bool) ([]rule, bool) {
	if n == "" || !number && !text {
		return nil, false
	}
	low, high := model.RuleMinLength, model.RuleMaxLength
	if number {
		low, high = model.RuleMin, model.RuleMax
	}
	switch l.name {
	case "min", "gte":
		return []rule{{low, n, l.line}}, true
	case "length":
		return []rule{{low, n, l.line}, {high, n, l.line}}, true
	}
	return []rule{{high, n, l.line}}, true
}

// numeral returns the number that a call gets, or "".
func (r *reader) numeral(l link) string {
	if len(l.args) == 0 {
		return ""
	}
	if n := strings.ReplaceAll(r.text(l.args[0]), "_", ""); numeral.MatchString(n) {
		return n
	}
	return ""
}

// values returns the texts of a list or of the arguments, or nil when one is not written there.
func (r *reader) values(args []*ts.Node) []string {
	if len(args) > 0 && args[0].Kind() == "array" {
		var in []*ts.Node
		for i := range args[0].NamedChildCount() {
			in = append(in, args[0].NamedChild(i))
		}
		args = in
	}
	var out []string
	for _, a := range args {
		m := quoted.FindStringSubmatch(r.text(a))
		if m == nil {
			return nil
		}
		if m[2] != "" {
			out = append(out, m[2])
		}
	}
	return out
}

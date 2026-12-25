package jscheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// test reads the parts of a condition that decide alone: the ones of an "or" that refuses, the ones of an "and" that
// accepts. good says which of both it is, and level how sure the refusal is.
func (r *reader) test(f *frame, n *ts.Node, good bool, level refusal) {
	n = bare(n)
	if n == nil {
		return
	}
	if n.Kind() == "unary_expression" {
		if f.mod.text(n.ChildByFieldName("operator")) == "!" {
			r.test(f, n.ChildByFieldName("argument"), !good, level)
		}
		return
	}
	if r.judged(f, n, good, level) {
		return
	}
	switch n.Kind() {
	case "binary_expression":
		left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
		switch op := f.mod.text(n.ChildByFieldName("operator")); op {
		case "||", "&&":
			if good == (op == "&&") {
				r.test(f, left, good, level)
				r.test(f, right, good, level)
			} else if !good && r.other(f, left, right) {
				r.test(f, left, good, level)
			}
		default:
			r.compare(f, comparison{n, bare(left), op, bare(right)}, good, level)
		}
	case "call_expression":
		if v := r.value(f, n, 0); v.kind == field { // if (!name.trim())
			r.truth(f, n, good, level)
		} else if !r.unique(f, n, good, level) {
			r.check(f, n, good, level)
		}
	default:
		r.truth(f, n, good, level)
	}
}

// truth reads a value that must be there, or must not.
func (r *reader) truth(f *frame, n *ts.Node, good bool, level refusal) {
	if v := r.value(f, n, 0); v.kind == field {
		if good {
			r.required(f, v.field, n, level)
		}
		return
	}
	if r.unique(f, n, good, level) {
		return
	}
	if on := n.ChildByFieldName("object"); n.Kind() == "member_expression" &&
		f.mod.text(n.ChildByFieldName("property")) == "length" { // if (!name.length)
		r.compare(f, comparison{n, n, ">", nil}, good, level)
	} else if on == nil && n.Kind() == "identifier" { // const right = isRight(email)
		r.steps++ // two names may have each other as a value
		if b := f.mod.lookup(n); b != nil && b.value != nil && len(b.path) == 0 && r.steps < maxSteps {
			switch v := bare(b.value); v.Kind() {
			case "call_expression", "binary_expression", "unary_expression":
				r.test(f, v, good, level)
			}
		}
	}
}

func (r *reader) required(f *frame, name string, at *ts.Node, level refusal) {
	if level > answered {
		r.add(f, name, model.RuleRequired, "", at)
	}
}

func (r *reader) add(f *frame, name string, kind model.RuleKind, value string, at *ts.Node) {
	r.rules = append(r.rules, rule{name, kind, value, f.mod, line(at)})
}

// comparison is a binary expression; without the right side, it compares with zero.
type comparison struct {
	node, left *ts.Node
	op         string
	right      *ts.Node
}

// mirrored is the comparison with its sides changed, and opposite the one that holds when it does not.
var (
	mirrored = map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<="}
	opposite = map[string]string{"<": ">=", "<=": ">", ">": "<=", ">=": "<", "==": "!=", "!=": "=="}
)

// compare reads a comparison of the length of a field, of a field with nothing, or of two fields.
func (r *reader) compare(f *frame, c comparison, good bool, level refusal) {
	op := c.op
	if op == "===" || op == "!==" {
		op = op[:2]
	}
	if opposite[op] == "" || r.repeated(f, c, op == "==" == good && (op == "==" || op == "!=")) {
		return
	}
	c.op = op
	limit, ok := r.limit(f, &c)
	if op = c.op; !good {
		op = opposite[op]
	}
	if ok {
		r.counted(f, c, op, limit, level)
		return
	}
	if f.mod.nothing(c.right) {
		r.nothing(f, c, op, level)
	}
}

// limit returns the number of a comparison, that it leaves on the right.
func (r *reader) limit(f *frame, c *comparison) (int, bool) {
	if c.right == nil {
		return 0, true
	}
	if limit, ok := r.space.number(f.mod, c.right); ok {
		return limit, true
	}
	limit, ok := r.space.number(f.mod, c.left)
	if ok {
		c.left = c.right
		if m := mirrored[c.op]; m != "" {
			c.op = m
		}
	}
	return limit, ok
}

// nothing reads what must be true of a value beside an empty one.
func (r *reader) nothing(f *frame, c comparison, op string, level refusal) {
	if v := r.value(f, c.left, 0); v.kind == field {
		if k := c.right.Kind(); op == "!=" && (k == "string" || k == "template_string") {
			r.required(f, v.field, c.node, level)
		}
	} else if op == "==" && c.right.Kind() != "false" {
		r.unique(f, c.left, false, level)
	}
}

// counted reads what must be true of a number: the length of a field, the place of a text or how many were found.
func (r *reader) counted(f *frame, c comparison, op string, limit int, level refusal) {
	bound := op + digits(limit)
	if on, name := f.mod.callee(c.left); on != nil && name == "indexOf" {
		some := slices.Contains([]string{">-1", "!=-1", ">=0", ">0"}, bound)
		if v, at := r.value(f, on, 0), first(args(c.left)); some && v.kind == field && f.mod.sign(at) {
			r.add(f, v.field, model.RuleEmail, "", c.node)
		}
		return
	}
	if c.left.Kind() == "member_expression" && f.mod.text(c.left.ChildByFieldName("property")) == "length" {
		if v := r.value(f, c.left.ChildByFieldName("object"), 0); v.kind == field {
			r.bound(f, v.field, op, limit, c.node, level)
			return
		}
	}
	if slices.Contains([]string{"<=0", "==0", "<1"}, bound) {
		r.unique(f, c.left, false, level)
	}
}

// bound adds the limit of a length.
func (r *reader) bound(f *frame, name, op string, limit int, at *ts.Node, level refusal) {
	lowest, highest := -1, -1
	switch op {
	case "<":
		highest = limit - 1
	case "<=":
		highest = limit
	case ">":
		lowest = limit + 1
	case ">=":
		lowest = limit
	case "==":
		lowest, highest = limit, limit
	case "!=":
		if limit == 0 {
			lowest = 1
		}
	}
	if lowest == 1 {
		r.required(f, name, at, level)
	} else if lowest > 1 {
		r.add(f, name, model.RuleMinLength, digits(lowest), at)
	}
	if highest > 0 && level > answered { // answering at once a long text may be the way that goes on
		r.add(f, name, model.RuleMaxLength, digits(highest), at)
	}
}

// repeated reads a comparison of a field with the one that repeats it, and reports whether it compares two fields.
// equal says that they must be the same.
func (r *reader) repeated(f *frame, c comparison, equal bool) bool {
	if c.right == nil {
		return false
	}
	a, b := r.value(f, c.left, 0), r.value(f, c.right, 0)
	if a.kind != field || b.kind != field || a.field == b.field {
		return false
	}
	if equal {
		switch {
		case repeats(b.field, a.field):
			r.add(f, b.field, model.RuleCustom, "equalTo:"+a.field, c.node)
		case repeats(a.field, b.field):
			r.add(f, a.field, model.RuleCustom, "equalTo:"+b.field, c.node)
		}
	}
	return true
}

var (
	repeatWord = regexp.MustCompile(`confirm(ation|ed)?|^conf|^con|^c|repeat(ed)?|^rep|re_?-?(type|enter)(d|ed)?|^re|` +
		`again|verify|[12]$|_2$`)
	repeatOnly = regexp.MustCompile(`^(confirm(ation|ed)?|repeat(ed)?|re_?type(d)?|verify|again)$`)
)

// repeats reports whether a field, by its name, asks again for another one: password2, confirm-email for email or
// confirm for password.
func repeats(name, of string) bool {
	name, of = strings.ToLower(name), strings.ToLower(of)
	if repeatOnly.MatchString(name) {
		return true
	}
	rest := strings.Trim(strings.Replace(name, repeatWord.FindString(name), "", 1), "_-")
	base := strings.TrimSuffix(strings.Trim(of, "_-"), "1")
	return rest != name && rest != "" && (strings.HasPrefix(base, rest) || strings.HasSuffix(base, rest))
}

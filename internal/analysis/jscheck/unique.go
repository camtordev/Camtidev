package jscheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

var (
	finder = regexp.MustCompile(`(?i)^(findOne|findUnique|findFirst|find|findAll|findMany|exists|count(Documents)?)$`)
	// named finders of a project whose code is not found: findByEmail, emailExists.
	namedFinder = regexp.MustCompile(`(?i)(find|get)\w*By[A-Z_]\w*$|exists?$|(is|already)\w*(taken|used|in_?use)$`)
	chained     = regexp.MustCompile(`^(lean|exec|select|populate|limit|collation|toArray)$`)
	runsSQL     = regexp.MustCompile(`(?i)^(query|execute|get|all|one|oneOrNone|getRow|q)$`)
	// forbidden matches the lists where a value that is found is refused for other reasons.
	forbidden = regexp.MustCompile(`(?i)ban|black_?list|block|deny|disposable|attempt|lock|token|session|reset|otp`)
	oneField  = regexp.MustCompile("(?is)^\\s*select\\b.*\\bwhere\\s+[\\w.`\"]+\\s*=\\s*(\\?|\\$1)" +
		`\s*(limit\s+\d+)?\s*;?\s*$`)
	identity = regexp.MustCompile(`(?i)(^|\.|_)id\b|Id\b`)
)

// unique reads a value found with a field that must not be there, and reports whether n is one.
func (r *reader) unique(f *frame, n *ts.Node, good bool, level refusal) bool {
	found := r.stored(f, n, 0)
	for _, name := range found {
		if good && level > answered {
			r.wanted[name] = true
		}
	}
	if !good && level == refused {
		for _, name := range found {
			r.add(f, name, model.RuleUnique, "", n)
		}
	}
	return len(found) > 0
}

// other reports whether a condition says that what was found is not the same record: "user && user.id !== me".
func (r *reader) other(f *frame, left, right *ts.Node) bool {
	left = bare(left)
	return left.Kind() == "identifier" && identity.MatchString(f.mod.text(right)) &&
		strings.Contains(f.mod.text(right), f.mod.text(left)) && len(r.stored(f, left, 0)) > 0
}

// stored returns the fields that an expression looks for among what the application keeps.
func (r *reader) stored(f *frame, n *ts.Node, hops int) []string {
	n = bare(n)
	if n == nil || hops > maxHops {
		return nil
	}
	switch n.Kind() {
	case "call_expression":
		return r.search(f, n, hops)
	case "subscript_expression":
		if f.mod.text(n.ChildByFieldName("index")) == "0" {
			return r.stored(f, n.ChildByFieldName("object"), hops+1)
		}
	case "member_expression":
		switch f.mod.text(n.ChildByFieldName("property")) {
		case "length", "rows", "rowCount":
			return r.stored(f, n.ChildByFieldName("object"), hops+1)
		}
	case "identifier":
		b := f.mod.lookup(n)
		if b == nil || slices.ContainsFunc(b.path, func(p string) bool { return p != "0" && p != "rows" }) {
			return nil
		}
		if b.fn != nil {
			return r.answered(f, b, hops)
		}
		return r.stored(f, b.value, hops+1)
	}
	return nil
}

// answered returns the fields of the search whose answer is the parameter of a function: find({email}, (err, user) =>
// {}) and find({email}).then(user => {}).
func (r *reader) answered(f *frame, b *binding, hops int) []string {
	list := b.fn.Parent()
	if list == nil || list.Kind() != "arguments" {
		return nil
	}
	on, name := f.mod.callee(list.Parent())
	switch {
	case on != nil && name == "then" && b.param == 0:
		return r.stored(f, on, hops+1)
	case b.param == 1:
		return r.stored(f, list.Parent(), hops+1)
	}
	return nil
}

// search returns the fields that a call looks for.
func (r *reader) search(f *frame, n *ts.Node, hops int) []string {
	if in := r.call(f, n); in != nil {
		return r.stored(in, result(in.fn), hops+1)
	}
	on, name := f.mod.callee(n)
	given := slices.DeleteFunc(args(n), isFunction)
	switch {
	case on != nil && chained.MatchString(name):
		return r.stored(f, on, hops+1)
	case forbidden.MatchString(f.mod.text(n.ChildByFieldName("function"))) || len(given) == 0:
		return nil
	case namedFinder.MatchString(name) && len(given) == 1 && bare(given[0]).Kind() != "object":
		return r.only(f, given[0])
	case on == nil:
		return nil
	case finder.MatchString(name) && bare(given[0]).Kind() == "object":
		return r.criteria(f, bare(given[0]))
	case runsSQL.MatchString(name) && len(given) == 2:
		return r.query(f, bare(given[0]), bare(given[1]))
	}
	return nil
}

// result returns what a function returns, or nil when it depends on a branch: a login looks for an email and returns
// nothing when the password is another.
func result(fn *ts.Node) *ts.Node {
	b := fn.ChildByFieldName("body")
	if b == nil || b.Kind() != "statement_block" {
		return b
	}
	list := named(b)
	if len(list) == 0 || list[len(list)-1].Kind() != "return_statement" ||
		slices.ContainsFunc(list, func(s *ts.Node) bool { return slices.Contains(branches, s.Kind()) }) {
		return nil
	}
	return first(named(list[len(list)-1]))
}

// query returns the field of a SQL that looks for only one.
func (r *reader) query(f *frame, text, params *ts.Node) []string {
	sql, ok := f.mod.literal(text)
	if given := named(params); ok && params.Kind() == "array" && len(given) == 1 &&
		oneField.MatchString(strings.ReplaceAll(sql, "\\\n", " ")) {
		return r.only(f, given[0])
	}
	return nil
}

// only returns the field of an expression as a list.
func (r *reader) only(f *frame, n *ts.Node) []string {
	if v := r.value(f, n, 0); v.kind == field {
		return []string{v.field}
	}
	return nil
}

// criteria returns the fields of a filter where each one is enough: {email}, {where: {email}}, {email: {$eq: email}}
// or {$or: [{email}, {name}]}. One with several together says nothing of each.
func (r *reader) criteria(f *frame, filter *ts.Node) []string {
	all, whole := f.mod.members(filter)
	if i := slices.IndexFunc(all, func(m member) bool { return m.name == "where" }); i >= 0 {
		if filter = bare(all[i].value); filter.Kind() != "object" {
			return nil
		}
		all, whole = f.mod.members(filter)
	}
	if !whole || len(all) != 1 || all[0].name == "_id" || all[0].name == "id" {
		return nil
	}
	name, v := all[0].name, bare(all[0].value)
	switch v.Kind() {
	case "array":
		if name == "$or" || name == "OR" || name == "[Op.or]" {
			return r.anyOf(f, named(v))
		}
		return nil
	case "object":
		if in, _ := f.mod.members(v); len(in) == 1 && (in[0].name == "$eq" || in[0].name == "equals") {
			return r.only(f, in[0].value)
		}
		return nil
	}
	return r.only(f, v)
}

// anyOf returns the fields of the filters of a list where one is enough.
func (r *reader) anyOf(f *frame, filters []*ts.Node) []string {
	var out []string
	for _, one := range filters {
		if one.Kind() == "object" {
			out = append(out, r.criteria(f, one)...)
		}
	}
	return out
}

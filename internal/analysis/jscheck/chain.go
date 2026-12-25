package jscheck

import (
	"regexp"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// The rules of a form may be declared with express-validator, as a chain that starts with the name of the field:
// check('email').isEmail(). A route gets the chains in a list, or from a function that returns it; the first versions
// of the library start them from the request, inside the handler.

var (
	chainModule = regexp.MustCompile(`require\(\s*['"]express-validator(/\w+)?['"]\s*\)`)
	chainStart  = regexp.MustCompile(`^(check|body)$`)
	// startInHandler are the methods that the first versions of the library add to the request.
	startInHandler = regexp.MustCompile(`^(checkBody|assert|check)$`)
	// chainResult matches the ways of asking the library for what is wrong: without one, a chain refuses nothing.
	chainResult = regexp.MustCompile(`\b(validationResult|validationErrors|getValidationResult)\b`)
)

// link is one call of a chain.
type link struct {
	name string
	node *ts.Node
}

// chain returns the calls of a chain in order, with what it starts from, or nil when the node is not one.
func (m *module) chain(n *ts.Node) (on *ts.Node, links []link) {
	for n = bare(n); n != nil && n.Kind() == "call_expression"; {
		before, name := m.callee(n)
		links = append([]link{{name, n}}, links...)
		on, n = before, before
	}
	return on, links
}

// validated reports whether a node is a chain of express-validator, outside of a handler.
func (s *space) validated(m *module, n *ts.Node) bool {
	on, links := m.chain(n)
	if on != nil || len(links) < 2 || !s.asksResult() {
		return false
	}
	start := bare(links[0].node.ChildByFieldName("function"))
	b := m.lookup(start)
	if b == nil || start.Kind() != "identifier" {
		return false
	}
	name := links[0].name
	if len(b.path) > 0 {
		name = b.path[len(b.path)-1]
	}
	return chainStart.MatchString(name) &&
		(strings.HasPrefix(b.source, "express-validator") || chainModule.MatchString(m.text(b.value)))
}

func (s *space) asksResult() bool {
	for _, m := range s.modules {
		if chainResult.Match(m.file.Src) {
			return true
		}
	}
	return false
}

// listed returns the chains that a function returns for the arguments of a call: its list, or the one of the case of a
// switch for the text that it gets.
func (s *space) listed(m *module, call *ts.Node, hops int) []entity {
	fn := s.eval(entity{m, bare(call.ChildByFieldName("function"))}, 0)
	if !fn.known() || !isFunction(fn.node) {
		return nil
	}
	from := result(fn.node)
	if asked, ok := m.literal(first(args(call))); ok && from == nil {
		walk(fn.node, func(c *ts.Node) {
			said, ok := fn.mod.literal(c.ChildByFieldName("value"))
			if c.Kind() == "switch_case" && ok && said == asked {
				walk(c, func(r *ts.Node) {
					if r.Kind() == "return_statement" && from == nil {
						from = first(named(r))
					}
				})
			}
		})
	}
	if from = bare(from); from == nil || from.Kind() != "array" {
		return nil
	}
	var out []entity
	for _, h := range s.handlers(entity{fn.mod, from}, hops+1) {
		if !isFunction(h.node) {
			out = append(out, h)
		}
	}
	return out
}

// started reads a chain that starts from the request, and reports whether n is one.
func (r *reader) started(f *frame, n *ts.Node) bool {
	on, links := f.mod.chain(n)
	if len(links) < 2 || !startInHandler.MatchString(links[0].name) || r.value(f, on, 0).kind != request ||
		!r.space.asksResult() {
		return false
	}
	r.chain(f, links)
	return true
}

// chain reads the calls of a chain for each field that it starts with.
func (r *reader) chain(f *frame, links []link) {
	names := []*ts.Node{first(args(links[0].node))}
	if names[0] != nil && names[0].Kind() == "array" {
		names = named(names[0])
	}
	for _, n := range names {
		name, ok := f.mod.literal(n)
		if !ok || !fieldName.MatchString(lastPart(name)) || strings.ContainsAny(name, "*[") {
			continue
		}
		from := len(r.rules)
		optional := r.links(f, name, links[1:])
		var kept []rule
		for _, x := range r.rules[from:] {
			if !optional || x.kind != model.RuleRequired {
				kept = append(kept, x)
			}
		}
		r.rules = append(r.rules[:from:from], kept...)
	}
}

// links reads the calls after the start of a chain, and reports whether the field may be empty. The ones after a
// condition are not for every form.
func (r *reader) links(f *frame, name string, links []link) (optional bool) {
	negated := false
	for _, l := range links {
		given := args(l.node)
		switch l.name {
		case "if":
			return optional
		case "not":
			negated = true
			continue
		case "optional":
			optional = true
		case "isEmpty":
			if negated {
				r.required(f, name, l.node, refused)
			}
		case "notEmpty":
			r.required(f, name, l.node, refused)
		case "exists":
			// An empty text exists, unless the options say that it does not.
			if len(given) == 1 && strings.Contains(strings.ToLower(f.mod.text(given[0])), "falsy") && !negated {
				r.required(f, name, l.node, refused)
			}
		case "custom":
			r.once(func() { r.custom(f, name, first(given)) })
		default:
			if !negated {
				r.rule(f, name, l)
			}
		}
		negated = false
	}
	return optional
}

// rule reads a check that an empty text does not pass.
func (r *reader) rule(f *frame, name string, l link) {
	given := args(l.node)
	from := len(r.rules)
	switch l.name {
	case "isEmail":
		r.add(f, name, model.RuleEmail, "", l.node)
	case "isAlpha", "isAlphanumeric":
		if len(given) == 0 {
			r.add(f, name, model.RulePattern, classes[l.name], l.node)
		}
	case "len", "isLength":
		r.limits(f, first(given), func(op string, limit int) { r.bound(f, name, op, limit, l.node, refused) })
	case "isInt", "isFloat":
		r.limits(f, first(given), func(op string, limit int) {
			kind := map[string]model.RuleKind{">=": model.RuleMin, "<=": model.RuleMax}[op]
			r.add(f, name, kind, digits(limit), l.node)
		})
	case "matches":
		r.pattern(f, l.node, name, first(given), true, refused)
	case "equals":
		if v := r.value(f, first(given), 0); v.kind == field && repeats(name, v.field) {
			r.add(f, name, model.RuleCustom, "equalTo:"+v.field, l.node)
		}
	case "isIn":
		r.closed(f, name, l.node, first(given))
	}
	for _, x := range r.rules[from:] {
		if fails(x) {
			r.required(f, name, l.node, refused)
			return
		}
	}
}

// fails reports whether an empty text breaks a rule.
func fails(x rule) bool {
	switch x.kind {
	case model.RuleEmail, model.RuleMinLength, model.RuleMin, model.RuleMax, model.RuleEnum:
		return true
	case model.RulePattern:
		re, err := regexp.Compile(x.value)
		return err == nil && !re.MatchString("")
	}
	return false
}

// limits reads the options {min, max} of a check.
func (r *reader) limits(f *frame, options *ts.Node, each func(op string, limit int)) {
	if options = bare(options); options == nil || options.Kind() != "object" {
		return
	}
	all, _ := f.mod.members(options)
	for _, o := range all {
		if limit, ok := r.space.number(f.mod, o.value); ok && limitOp[o.name] != "" {
			each(limitOp[o.name], limit)
		}
	}
}

// closed reads a list of the values that a field can have.
func (r *reader) closed(f *frame, name string, at, n *ts.Node) {
	if bare(n) == nil {
		return
	}
	e := r.space.eval(entity{f.mod, bare(n)}, 0)
	if !e.known() || e.node == nil || e.node.Kind() != "array" {
		return
	}
	var values []string
	for _, v := range named(e.node) {
		said, ok := e.mod.literal(v)
		if !ok || said == "" || strings.Contains(said, ",") {
			return
		}
		values = append(values, said)
	}
	if len(values) > 0 {
		r.add(f, name, model.RuleEnum, strings.Join(values, ","), at)
	}
}

// custom reads a function that gets the value of the field and {req}: it refuses the form with an error, a promise that
// is rejected or a false value.
func (r *reader) custom(f *frame, name string, n *ts.Node) {
	if n == nil {
		return
	}
	fn := r.space.eval(entity{f.mod, bare(n)}, 0)
	if !fn.known() || !isFunction(fn.node) {
		return
	}
	in := &frame{mod: fn.mod, fn: fn.node, depth: f.depth + 1, given: []value{{kind: field, field: name}, {kind: meta}}}
	r.function(in, fn.node)
	if last := result(fn.node); last != nil {
		r.test(in, last, true, refused)
	}
}

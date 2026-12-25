package jscheck

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// defaultStrategy is the name that passport-local gives to a strategy without one.
const defaultStrategy = "local"

// register notes a strategy of passport-local given to passport.use. A name used twice is of nobody.
func (s *space) register(m *module, call *ts.Node) {
	_, name := m.callee(call)
	given := args(call)
	if name != "use" || len(given) == 0 || len(given) > 2 {
		return
	}
	as := defaultStrategy
	if len(given) == 2 {
		var ok bool
		if as, ok = m.literal(given[0]); !ok {
			return
		}
	}
	made := s.eval(entity{m, given[len(given)-1]}, 0)
	if !made.known() || made.node == nil || !made.mod.localStrategy(made.node) {
		return
	}
	if _, again := s.strategies[as]; again {
		made = entity{}
	}
	s.strategies[as] = made
}

// localStrategy reports whether an expression makes a strategy of passport-local.
func (m *module) localStrategy(n *ts.Node) bool {
	if n.Kind() != "new_expression" {
		return false
	}
	class := bare(n.ChildByFieldName("constructor"))
	if class.Kind() != "identifier" {
		name := strings.ToLower(m.text(class))
		return strings.HasSuffix(name, ".strategy") && strings.Contains(name, "local")
	}
	if b := m.lookup(class); b != nil {
		return b.source == "passport-local" || localModule.MatchString(m.text(b.value))
	}
	return false
}

var localModule = regexp.MustCompile(`require\(\s*['"]passport-local['"]\s*\)`)

// authenticated returns the strategy of passport.authenticate('local-signup', ...).
func (s *space) authenticated(m *module, n *ts.Node) entity {
	on, name := m.callee(n)
	if given := args(n); on != nil && name == "authenticate" && len(given) > 0 {
		if as, ok := m.literal(given[0]); ok {
			return s.strategies[as]
		}
	}
	return entity{}
}

// strategy reads the function that a strategy checks a user with. Its parameters are two fields of the form, that the
// library asks for before it calls the function.
func (r *reader) strategy(at entity) {
	given := args(at.node)
	names := []string{"username", "password"}
	call := []value{}
	if len(given) == 2 {
		options := r.space.eval(entity{at.mod, given[0]}, 0)
		if !options.known() || options.node == nil || options.node.Kind() != "object" {
			return
		}
		all, whole := options.mod.members(options.node)
		if !whole {
			return
		}
		for _, o := range all {
			i := slices.Index([]string{"usernameField", "passwordField"}, o.name)
			if i >= 0 {
				names[i], _ = options.mod.literal(bare(o.value))
			} else if o.name == "passReqToCallback" && bare(o.value).Kind() == "true" {
				call = append(call, value{kind: request})
			}
		}
	}
	f := &frame{mod: at.mod}
	for _, name := range names {
		if !fieldName.MatchString(name) {
			call = append(call, value{})
			continue
		}
		call = append(call, value{kind: field, field: name})
		r.add(f, name, model.RuleRequired, "", at.node)
	}
	if len(given) == 0 {
		return
	}
	verify := r.space.eval(entity{at.mod, given[len(given)-1]}, 0)
	if !verify.known() || !isFunction(verify.node) {
		return
	}
	r.function(&frame{mod: verify.mod, fn: verify.node, given: append(call, value{kind: done})}, verify.node)
}

// stores matches the calls that keep a form: an authentication after them does not check it, only starts the session.
var stores = regexp.MustCompile(`(?i)(create|save|insert|register|signup|add)\w*\(|insert\s+into`)

// session reads passport.authenticate('local', callback)(req, res, next) inside a handler.
func (r *reader) session(f *frame, call *ts.Node) {
	n := bare(call.ChildByFieldName("function"))
	if n.Kind() != "call_expression" || scopeOf(n).Id() != f.fn.Id() {
		return
	}
	before := string(f.mod.file.Src[f.fn.ChildByFieldName("body").StartByte():n.StartByte()])
	if at := r.space.authenticated(f.mod, n); at.known() && !stores.MatchString(before) {
		r.once(func() { r.strategy(at) })
	}
}

// done reads what a strategy answers: done(error), done(null, false, { message }) or done(null, user).
func (r *reader) done(f *frame, given []*ts.Node) refusal {
	switch {
	case len(given) == 0:
		return accepted
	case !f.mod.nothing(given[0]):
		return refused
	case len(given) == 1 || bare(given[1]).Kind() != "false":
		return accepted
	case len(given) == 2 || f.mod.nothing(given[2]) || r.succeeds(f, bare(given[2])):
		return returned
	}
	return refused
}

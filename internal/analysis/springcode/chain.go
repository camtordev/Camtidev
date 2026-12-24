package springcode

import (
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/camtordev/bunji/internal/model"
)

// Methods of the configuration of Spring Security, of every version.
var (
	authorizeMethods = []string{"authorizeRequests", "authorizeHttpRequests", "authorizeExchange"}
	matcherMethods   = []string{"antMatchers", "mvcMatchers", "requestMatchers", "pathMatchers"}
	// opaqueMethods choose requests in a way that the patterns do not tell.
	opaqueMethods = []string{"regexMatchers", "dispatcherTypeMatchers", "matchers"}
	anyMethods    = []string{"anyRequest", "anyExchange"}
	// scopeMethods choose the requests that a whole chain takes.
	scopeMethods = []string{"securityMatcher", "antMatcher", "mvcMatcher", "requestMatcher"}
	// loginMethods are the pages that permitAll opens in a login or a logout.
	loginMethods = []string{"loginPage", "loginProcessingUrl", "failureUrl", "logoutUrl", "logoutSuccessUrl"}
	// optionalBeans are the annotations of a configuration that is not always there.
	optionalBeans = []string{"Profile", "Conditional"}
)

// rule says who enters to the requests of a matcher; the first one that matches decides.
type rule struct {
	on       matcher
	who      access
	evidence model.Evidence
}

// chain is a filter chain of Spring Security.
type chain struct {
	// scope are the requests it takes, nil for all.
	scope *matcher
	rules []rule
	// optional is true when the chain is not always there.
	optional bool
}

// event is a call of the configuration in the order it runs, or the end of a lambda, without a name.
type event struct {
	name string
	node *ts.Node
	// sure is false inside a condition or a loop.
	sure bool
}

// events lists the calls on a node: first the ones before in the chain, then the call and what its lambda does.
func events(f *javaFile, n *ts.Node, sure bool, out []event) []event {
	if n == nil {
		return out
	}
	switch n.Kind() {
	case kindCall:
		out = events(f, n.ChildByFieldName("object"), sure, out)
		out = append(out, event{name: f.field(n, "name"), node: n, sure: sure})
		for _, a := range args(n) {
			if a.Kind() == kindLambda {
				out = events(f, a.ChildByFieldName("body"), sure, out)
				out = append(out, event{})
			}
		}
		return out
	case kindIf, "for_statement", "enhanced_for_statement", "while_statement", "ternary_expression",
		"switch_expression":
		sure = false
	}
	for _, c := range named(n) {
		out = events(f, c, sure, out)
	}
	return out
}

// chains reads the filter chains of the project, and the rules of the paths that Spring Security ignores.
func (p *project) chains() (all []*chain, ignored []rule) {
	for _, f := range p.files {
		each(f.tree.RootNode(), kindMethod, func(m *ts.Node) {
			evs := events(f, m.ChildByFieldName("body"), true, nil)
			has := func(names ...string) bool {
				return slices.ContainsFunc(evs, func(e event) bool { return slices.Contains(names, e.name) })
			}
			switch {
			case has(authorizeMethods...):
				r := &chainReader{p: p, file: f, class: f.className(m), chain: &chain{optional: optional(f, m)}}
				r.read(evs)
				all = append(all, r.chain)
			case has("ignoring"):
				r := &chainReader{p: p, file: f, class: f.className(m), chain: &chain{}, ignoring: true}
				r.read(evs)
				ignored = append(ignored, r.chain.rules...)
			}
		})
	}
	return all, ignored
}

// optional reports whether a method, or its class, only counts in some profile or under a condition.
func optional(f *javaFile, m *ts.Node) bool {
	decls := []*ts.Node{m}
	if c := class(m); c != nil {
		decls = append(decls, c)
	}
	for _, d := range decls {
		for _, a := range f.annotations(d) {
			if slices.ContainsFunc(optionalBeans, func(o string) bool { return strings.HasPrefix(a.name, o) }) {
				return true
			}
		}
	}
	return false
}

// chainReader turns the calls of a configuration into rules.
type chainReader struct {
	p     *project
	file  *javaFile
	class string
	chain *chain
	// pending is the matcher that waits for its rule.
	pending *matcher
	// login are the pages of the login or logout being configured.
	login []string
	// scoping is true while the matchers choose the requests of the chain, and ignoring the ones left out of all.
	scoping, ignoring bool
	authorizing       bool
}

func (r *chainReader) read(evs []event) {
	for _, e := range evs {
		switch {
		case e.name == "" || e.name == "and":
			r.pending, r.login, r.scoping = nil, nil, false
		case slices.Contains(authorizeMethods, e.name):
			r.authorizing, r.scoping = true, false
		case slices.Contains(loginMethods, e.name):
			if urls, ok := r.p.many(r.at(e.node), args(e.node), 0); ok {
				r.login = append(r.login, urls...)
			}
		case r.scopes(e), r.chooses(e):
		default:
			r.decide(e)
		}
	}
}

func (r *chainReader) at(n *ts.Node) expr { return expr{file: r.file, class: r.class, node: n} }

// scopes reads the calls that select the requests of the whole chain, and reports whether e is one.
func (r *chainReader) scopes(e event) bool {
	given := args(e.node)
	switch {
	case slices.Contains(scopeMethods, e.name):
		r.scope(r.p.matcherOf(r.at(e.node), given), e.sure)
		return true
	case e.name == "securityMatchers",
		e.name == "requestMatchers" && !r.authorizing && (len(given) == 0 || given[0].Kind() == kindLambda):
		r.scoping = true
		return true
	}
	return false
}

// chooses reads the calls that select the requests of a rule, and reports whether e is one.
func (r *chainReader) chooses(e event) bool {
	given := args(e.node)
	var m matcher
	switch {
	case e.name == "not" && r.pending != nil:
		m = matcher{opaque: true}
	case slices.Contains(anyMethods, e.name):
		m = matcher{any: true}
	case slices.Contains(opaqueMethods, e.name):
		m = r.p.matcherOf(r.at(e.node), given)
		m.opaque = m.opaque || e.name != "dispatcherTypeMatchers"
		m.paths = nil
	case slices.Contains(matcherMethods, e.name):
		m = r.p.matcherOf(r.at(e.node), given)
	default:
		return false
	}
	m.opaque = m.opaque || !e.sure
	switch {
	case r.scoping:
		r.scope(m, e.sure)
	case r.ignoring:
		r.chain.rules = append(r.chain.rules, rule{on: m, who: access{kind: accessPublic}})
	default:
		r.pending = &m
	}
	return true
}

func (r *chainReader) scope(m matcher, sure bool) {
	m.opaque = m.opaque || !sure
	if r.chain.scope != nil {
		m.paths = append(m.paths, r.chain.scope.paths...)
		m.opaque = m.opaque || r.chain.scope.opaque
	}
	r.chain.scope = &m
}

// decide reads the calls that say who enters. permitAll after a login page opens that page.
func (r *chainReader) decide(e event) {
	who, isRule := r.p.chainAccess(r.at(e.node), e.name)
	if !isRule {
		return
	}
	if r.pending != nil {
		at := e.node.ChildByFieldName("name")
		r.chain.rules = append(r.chain.rules, rule{on: *r.pending, who: who, evidence: r.file.evidence(at)})
		r.pending = nil
		return
	}
	if who.kind == accessPublic && len(r.login) > 0 {
		open := rule{on: matcher{paths: r.login}, who: who}
		r.chain.rules = append([]rule{open}, r.chain.rules...)
		r.login = nil
	}
}

// decision returns who enters to a route by the filter chains, with the line that says it.
func decision(all []*chain, ignored []rule, method, uri string) (access, model.Evidence) {
	for _, r := range ignored {
		if r.on.match(method, uri) != no {
			return access{}, model.Evidence{}
		}
	}
	var scoped, open []*chain
	for _, c := range all {
		if c.optional {
			return access{}, model.Evidence{}
		}
		if c.scope == nil {
			open = append(open, c)
			continue
		}
		switch c.scope.match(method, uri) {
		case yes:
			scoped = append(scoped, c)
		case unsure:
			return access{}, model.Evidence{}
		}
	}
	if len(scoped) == 0 {
		scoped = open
	}
	var who access
	var at model.Evidence
	for i, c := range scoped { // without the order of the chains, all of them must say the same
		w, ev := c.decide(method, uri)
		if i > 0 && !w.equal(who) {
			return access{}, model.Evidence{}
		}
		who, at = w, ev
	}
	return who, at
}

func (c *chain) decide(method, uri string) (access, model.Evidence) {
	for _, r := range c.rules {
		switch r.on.match(method, uri) {
		case yes:
			return r.who, r.evidence
		case unsure:
			return access{}, model.Evidence{}
		}
	}
	return access{}, model.Evidence{}
}

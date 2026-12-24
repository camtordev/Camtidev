package springcode

import (
	"regexp"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// Names of the guards. A role or a permission follows its prefix: "role:ADMIN", "authority:orders:read". When any of
// several is enough they come together: "role:ADMIN|EDITOR".
const (
	guardSession   = "authenticated"
	guardNobody    = "denyAll"
	guardRole      = "role:"
	guardAuthority = "authority:"
	// springRole is what Spring puts before the name of a role to make it an authority.
	springRole = "ROLE_"
)

// accessKind says who enters: everybody (public), the ones that pass guards, or unknown.
type accessKind int

const (
	accessUnknown accessKind = iota
	accessPublic
	accessGuarded
)

type access struct {
	kind   accessKind
	guards []string
}

func guarded(names ...string) access { return access{kind: accessGuarded, guards: names} }

func (a access) equal(b access) bool { return a.kind == b.kind && slices.Equal(a.guards, b.guards) }

// simpleAccess are the rules without arguments, of the filter chain and of the expressions.
var simpleAccess = map[string]access{
	"permitAll": {kind: accessPublic}, "anonymous": {kind: accessPublic}, "isAnonymous": {kind: accessPublic},
	"authenticated": guarded(guardSession), "fullyAuthenticated": guarded(guardSession),
	"rememberMe": guarded(guardSession), "isAuthenticated": guarded(guardSession),
	"isFullyAuthenticated": guarded(guardSession), "isRememberMe": guarded(guardSession),
	"denyAll": guarded(guardNobody),
}

// roleAccess are the rules that ask for a role or an authority.
var roleAccess = map[string]string{"hasRole": guardRole, "hasAnyRole": guardRole,
	"hasAuthority": guardAuthority, "hasAnyAuthority": guardAuthority}

// oneOf is the guard that asks for any of some names. An authority such as ROLE_ADMIN is the role ADMIN.
func oneOf(prefix string, names []string) access {
	if len(names) == 0 {
		return access{}
	}
	names = slices.Clone(names)
	isRole := func(n string) bool { return strings.HasPrefix(n, springRole) }
	if prefix == guardRole || !slices.ContainsFunc(names, func(n string) bool { return !isRole(n) }) {
		prefix = guardRole
		for i, n := range names {
			names[i] = strings.TrimPrefix(n, springRole)
		}
	}
	return guarded(prefix + strings.Join(names, "|"))
}

// chainAccess reads a rule of the filter chain, such as hasRole("ADMIN"). isRule is false for any other method.
func (p *project) chainAccess(e expr, name string) (a access, isRule bool) {
	if a, ok := simpleAccess[name]; ok {
		return a, true
	}
	if prefix, ok := roleAccess[name]; ok {
		return oneOf(prefix, p.names(e, args(e.node))), true
	}
	switch name {
	case "access":
		given := args(e.node)
		if len(given) == 1 && given[0].Kind() == kindNew && len(args(given[0])) == 1 {
			given = args(given[0]) // new WebExpressionAuthorizationManager("...")
		}
		if len(given) == 1 {
			if text, ok := p.texts(expr{file: e.file, class: e.class, node: given[0]}, 0); ok && len(text) == 1 {
				return expression(text[0]), true
			}
		}
		return access{}, true
	case "hasIpAddress", "hasVariable":
		return access{}, true
	}
	return access{}, false
}

// names are the names of roles or authorities of some arguments. One that is computed, such as Role.ADMIN.name(),
// gives the name of its constant.
func (p *project) names(e expr, nodes []*ts.Node) []string {
	var out []string
	for _, n := range nodes {
		e.node = n
		if got, ok := p.texts(e, 0); ok {
			out = append(out, got...)
			continue
		}
		for n != nil && n.Kind() == kindCall {
			n = n.ChildByFieldName("object")
		}
		if n == nil || n.Kind() != kindIdentifier && n.Kind() != kindField {
			return nil
		}
		text := e.file.text(n)
		out = append(out, text[strings.LastIndexByte(text, '.')+1:])
	}
	return out
}

var (
	spelCall = regexp.MustCompile(`^(\w+)\s*(?:\(\s*([^()]*)\))?$`)
	spelAnd  = regexp.MustCompile(`(?i)\s+and\s+|\s*&&\s*`)
	spelOr   = regexp.MustCompile(`(?i)\s+or\s+|\|\|`)
	comma    = regexp.MustCompile(`\s*,\s*`)
	spelOpen = regexp.MustCompile(`\b(permitAll|isAnonymous)\b`)
)

// expression reads an expression of Spring Security, such as hasRole('ADMIN') and #id == principal.id. The parts that
// are not one of its own functions are guards as they are written.
func expression(text string) access {
	text = strings.TrimSpace(text)
	if spelOr.MatchString(text) {
		if spelOpen.MatchString(text) {
			return access{}
		}
		return guarded(plain(text))
	}
	parts := spelAnd.Split(text, -1)
	var out []string
	for _, part := range parts {
		a := function(strings.TrimSpace(part))
		if a.kind == accessPublic {
			continue
		}
		if a.kind == accessUnknown {
			if strings.Count(part, "(") != strings.Count(part, ")") { // the "and" is inside parentheses
				return guarded(plain(text))
			}
			a = guarded(plain(part))
		}
		out = append(out, a.guards...)
	}
	if len(out) == 0 {
		return access{kind: accessPublic}
	}
	return guarded(out...)
}

// function reads a call to a function of Spring Security in an expression.
func function(text string) access {
	m := spelCall.FindStringSubmatch(text)
	if m == nil {
		return access{}
	}
	if a, ok := simpleAccess[m[1]]; ok {
		return a
	}
	prefix, ok := roleAccess[m[1]]
	if !ok {
		return access{}
	}
	var names []string
	for _, n := range strings.Split(m[2], ",") {
		n = strings.TrimSpace(n)
		if len(n) < 3 || n[0] != '\'' && n[0] != '"' {
			return access{}
		}
		names = append(names, n[1:len(n)-1])
	}
	return oneOf(prefix, names)
}

// plain writes an expression in one line and without commas, which separate the guards of a list.
func plain(text string) string {
	return comma.ReplaceAllString(strings.Join(strings.Fields(text), " "), "|")
}

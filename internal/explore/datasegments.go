package explore

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// dataValues tell which segments of a path are data, so that /user/demo is the route /user/{id}, the same screen for
// every user, instead of a screen of its own that the declared /user/<username> never meets (albumy, microblog,
// flasky).
//
// Two things prove it, never a guess: the segment is the login of a test user, or its part before "@"; or the code
// declares a route with a parameter in its place and none with the segment itself. The first segment is never data
// (/admin/usuarios stays, even with a user called admin) unless the framework itself listed a route such as /{url}, nor
// is any segment that a declared route has as a literal. urlhub has one page for each of its links at the root, and
// each one was taken for another screen.
type dataValues struct {
	// logins are the names of the test users.
	logins map[string]bool
	// literal are the declared routes without parameters, and patterns the segments of the ones with them.
	literal  map[string]bool
	patterns [][]string
	// complete says that the framework itself gave its routes, so none is missing: only then can the first segment of
	// an address be data.
	complete bool
}

// screenWords are last segments that name a screen of their own in every framework. If the analysis missed the route
// /clientes/nuevo, the declared /clientes/{id} must not swallow it.
var screenWords = regexp.MustCompile(`(?i)^(new|nuev[oa]|create|crear|add|agregar|edit|editar|delete|eliminar|` +
	`search|buscar|list|lista|settings|ajustes|profile|perfil|export|exportar|import|importar|index|all|todos|` +
	`log-?in|log-?out|sign-?(in|up|out)|register|registro|admin|dashboard|about|help|ayuda)$`)

// newDataValues collects the logins of the roles, minus the literal segments of the declared routes, and the declared
// routes with a parameter (patterns).
func newDataValues(roles []Role, declared []string, patterns ...string) dataValues {
	literal := map[string]bool{}
	v := dataValues{logins: map[string]bool{}, literal: map[string]bool{}}
	for _, d := range append(slices.Clone(declared), patterns...) {
		for _, s := range strings.Split(d, "/") {
			literal[strings.ToLower(s)] = true
		}
	}
	for _, d := range declared {
		v.literal[pattern(d)] = true
	}
	for _, d := range patterns {
		v.patterns = append(v.patterns, strings.Split(d, "/"))
	}
	// The most specific one wins: /tag/recent/{id} before /tag/{id}/{id}.
	slices.SortStableFunc(v.patterns, func(a, b []string) int { return params(a) - params(b) })
	for _, r := range roles {
		login := strings.ToLower(strings.TrimSpace(r.Login))
		local, _, _ := strings.Cut(login, "@")
		for _, s := range []string{login, local} {
			if len(s) >= 2 && !literal[s] {
				v.logins[s] = true
			}
		}
	}
	return v
}

// pattern is the route pattern of a path with the segments known to be data as {id}.
func (v dataValues) pattern(p string) string {
	out := pattern(p)
	parts := strings.Split(out, "/")
	for i := 2; i < len(parts); i++ { // parts[0] is empty, parts[1] the first segment
		seg, err := url.PathUnescape(parts[i])
		if err != nil {
			seg = parts[i]
		}
		if v.logins[strings.ToLower(seg)] {
			parts[i] = paramSegment
		}
	}
	if out = strings.Join(parts, "/"); v.literal[out] {
		return out
	}
	for _, d := range v.patterns {
		if (len(d) > 2 && d[1] != paramSegment || v.complete) && matchesPattern(d, parts) {
			return strings.Join(d, "/")
		}
	}
	return out
}

// params counts the parameters of a declared pattern.
func params(d []string) int {
	n := 0
	for _, s := range d {
		if s == paramSegment {
			n++
		}
	}
	return n
}

// matchesPattern reports whether the declared pattern d serves the path of parts, with a word of data in every
// parameter.
func matchesPattern(d, parts []string) bool {
	if len(d) != len(parts) || parts[1] == "" {
		return false
	}
	for i := range d {
		if d[i] == parts[i] {
			continue
		}
		if d[i] != paramSegment || screenWords.MatchString(parts[i]) {
			return false
		}
	}
	return true
}

// linkTarget is linkTarget with the known data segments as {id} in the pattern.
func (v dataValues) linkTarget(base *url.URL, href string) (target, bool) {
	t, ok := linkTarget(base, href)
	if ok {
		t.pattern = v.pattern(t.path)
	}
	return t, ok
}

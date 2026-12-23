package explore

import (
	"net/url"
	"strings"
)

// dataValues are path segments the exploration knows to be data: the login of each test user and the part of an
// email before "@". A profile at /user/demo is then the route /user/{id}, the same screen for every user, instead
// of a screen of its own that the declared /user/<username> never meets (albumy, microblog, flasky).
//
// Only values known for certain count, never a guess: a segment such as "nuevo" stays a route. The first segment
// is never replaced (/admin/usuarios stays, even with a user called admin), nor any segment that a declared route
// has as a literal.
type dataValues map[string]bool

// newDataValues collects the values of the roles, minus the literal segments of the declared routes.
func newDataValues(roles []Role, declared []string) dataValues {
	literal := map[string]bool{}
	for _, d := range declared {
		for _, s := range strings.Split(d, "/") {
			literal[strings.ToLower(s)] = true
		}
	}
	v := dataValues{}
	for _, r := range roles {
		login := strings.ToLower(strings.TrimSpace(r.Login))
		local, _, _ := strings.Cut(login, "@")
		for _, s := range []string{login, local} {
			if len(s) >= 2 && !literal[s] {
				v[s] = true
			}
		}
	}
	return v
}

// pattern is the route pattern of a path with the known data segments as {id}.
func (v dataValues) pattern(p string) string {
	out := pattern(p)
	if len(v) == 0 {
		return out
	}
	parts := strings.Split(out, "/")
	for i := 2; i < len(parts); i++ { // parts[0] is empty, parts[1] the first segment
		seg, err := url.PathUnescape(parts[i])
		if err != nil {
			seg = parts[i]
		}
		if v[strings.ToLower(seg)] {
			parts[i] = paramSegment
		}
	}
	return strings.Join(parts, "/")
}

// linkTarget is linkTarget with the known data segments as {id} in the pattern.
func (v dataValues) linkTarget(base *url.URL, href string) (target, bool) {
	t, ok := linkTarget(base, href)
	if ok {
		t.pattern = v.pattern(t.path)
	}
	return t, ok
}

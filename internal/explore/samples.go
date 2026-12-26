package explore

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// oneUse matches the routes whose parameter is a secret sent by mail or by a provider: any other value shows only an
// error page, which would pass for the real one.
var oneUse = regexp.MustCompile(`(?i)reset|restore|recover|activat|confirm|verif|token|callback|invit|unsubscribe|` +
	`password|key|hash|signature`)

// maxSamples bounds the addresses tried for one declared route.
const maxSamples = 4

// visitPatterns visits the declared routes with a parameter that no link reached, such as the edition of a category
// that only a script opens. The values are the ones that other routes of the system showed, never invented ones other
// than the first IDs; an address that does not answer leaves no trace, since the value may be the reason.
func (r *run) visitPatterns(ctx context.Context) error {
	for _, declared := range r.in.Patterns {
		route := r.data.pattern(declared)
		if asks := r.asks(route); asks || r.triable(route) {
			if err := r.visitDeclared(ctx, route, asks); err != nil {
				return err
			}
		}
	}
	return nil
}

// visitDeclared visits a declared route with a parameter as each role, until the limit; asks says that it deletes, or
// asks whether to. A route left out stays as declared: it was never known to answer.
func (r *run) visitDeclared(ctx context.Context, route string, asks bool) error {
	for _, role := range r.roles {
		tab, ok := r.tabs[role.Name]
		if !ok || !r.loggedIn(role.Name) || r.limit() != "" {
			continue
		}
		if err := r.visitPattern(ctx, tab, role, route); err != nil {
			return err
		}
		if !asks {
			continue
		}
		if err := r.putBack(ctx, role.Name, route); err != nil {
			return err
		}
	}
	return nil
}

// putBack restores the data after a route that deletes was opened: it asks first, or it has just deleted.
func (r *run) putBack(ctx context.Context, role, route string) error {
	if err := r.reset(ctx, destructive{role: role, action: route}, ResetAfter); err != nil {
		return err
	}
	return r.reenter(ctx)
}

// triable reports whether a declared route can be tried with values: it is not known yet, and it neither needs a
// secret, destroys nor ends the session.
func (r *run) triable(route string) bool {
	return !deletes(route) && r.untried(route)
}

// asks reports whether a declared route deletes, or asks whether to, and can be tried because the data is put back
// after it. Its link may depend on the data: django-locallibrary only offers to delete an author without books.
func (r *run) asks(route string) bool {
	return r.c.deps.Resetter != nil && deletes(route) && r.untried(route)
}

func deletes(route string) bool {
	return destructiveName.MatchString(strings.ReplaceAll(route, "/", " "))
}

func (r *run) untried(route string) bool {
	return !oneUse.MatchString(route) && !endsSession.MatchString(route) && !devTool.MatchString(route) &&
		!r.skip(route) && !r.isLater(route) && r.known[route] == nil
}

// visitPattern visits route as role with the first sample that answers with the route itself.
func (r *run) visitPattern(ctx context.Context, tab Tab, role Role, route string) error {
	if r.visited[role.Name][route] {
		return nil
	}
	for _, path := range r.samples(route, role) {
		if excluded(r.in.Exclude, path) {
			continue
		}
		page, err := r.open(ctx, tab, r.base.String()+path)
		if err != nil {
			return fmt.Errorf("%w: visit %s: %w", ErrBrowser, path, err)
		}
		if page.Status >= 400 || page.TimedOut || accessOf(r.data, route, page) != AccessAllowed {
			continue
		}
		if _, err := r.visit(ctx, tab, role.Name, item{path: path, route: route, page: &page}); err != nil {
			return err
		}
		// It answers, but nothing in the interface leads to it. Its links are known now, for the next phase.
		r.known[route].declared, r.known[route].linked = true, false
		return nil
	}
	return nil
}

// samples returns the addresses to try for a route with parameters: each parameter takes the values that known
// addresses have after the same segment (/category/3 gives 3 to /admin/category/{id}/edit), the ones of the role first,
// then the first IDs, since a system may protect the first one (the default category of bluelog), then the user name of
// the role.
func (r *run) samples(route string, role Role) []string {
	local, _, _ := strings.Cut(role.Login, "@")
	paths := []string{""}
	parts := strings.Split(strings.TrimPrefix(route, "/"), "/")
	for i, part := range parts {
		values := []string{part}
		if part == paramSegment {
			values = r.valuesFor(parts, i, role.Name, local)
		}
		var next []string
		for _, p := range paths {
			for _, v := range values {
				next = append(next, p+"/"+v)
			}
		}
		paths = next[:min(len(next), maxSamples)]
	}
	return paths
}

// valuesFor returns the values to try for the parameter of a route at i.
func (r *run) valuesFor(parts []string, i int, role, local string) []string {
	var values []string
	if i > 0 {
		if v := r.owned[[2]string{role, singular(parts[i-1])}]; v != "" {
			values = append(values, v)
		}
		values = append(values, r.valuesAfter(parts[i-1])...)
	}
	values = append(values, "1", "2", local)
	seen := map[string]bool{"": true}
	return slices.DeleteFunc(values, func(v string) bool {
		again := seen[v]
		seen[v] = true
		return again
	})
}

// valuesAfter returns, sorted, up to two data segments that follow segment in the known addresses.
func (r *run) valuesAfter(segment string) []string {
	if segment == paramSegment {
		return nil
	}
	var out []string
	for _, route := range sortedKeys(r.known) {
		sample := strings.Split(strings.Trim(r.known[route].sample, "/"), "/")
		pattern := strings.Split(strings.Trim(route, "/"), "/")
		for i := 1; i < len(sample) && i < len(pattern); i++ {
			if singular(sample[i-1]) == singular(segment) && pattern[i] == paramSegment &&
				!slices.Contains(out, sample[i]) {
				out = append(out, sample[i])
			}
		}
	}
	slices.Sort(out)
	return out[:min(len(out), 2)]
}

// singular lets /users/3 give its value to /user/{id}.
func singular(s string) string { return strings.TrimSuffix(strings.ToLower(s), "s") }

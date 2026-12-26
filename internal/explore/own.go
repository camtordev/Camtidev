package explore

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

// Many pages open only for the owner of a record: the edition of a post, the detail of an order. The records that the
// system showed belong to others, but the valid values of a form create one of the role that sent them
// (Django-WebApp, whose /post/{id}/update refuses everybody else).

var recordNumber = regexp.MustCompile(`^\d+$`)

// noteOwn remembers the record that a role created with an accepted form: the page of the record where it led, or the
// newest one that the list where it led has a link to.
func (r *run) noteOwn(f form, after Page) {
	if f.role == AnonymousRole {
		return
	}
	at := pathOf(after.URL)
	if r.data.pattern(at) != f.route && r.own(f.role, at) {
		return
	}
	newest, path := 0, ""
	for _, e := range after.Elements {
		u, err := r.base.Parse(e.Href)
		if e.Href == "" || err != nil || u.Host != r.base.Host {
			continue
		}
		if _, value, ok := r.recordIn(u.Path); ok && recordNumber.MatchString(value) {
			if n, err := strconv.Atoi(value); err == nil && n > newest {
				newest, path = n, u.Path
			}
		}
	}
	if path != "" {
		r.own(f.role, path)
	}
}

// own keeps the record of an address as one of role, and reports whether the address has one. The first record of each
// kind is enough.
func (r *run) own(role, path string) bool {
	kind, value, ok := r.recordIn(path)
	if !ok {
		return false
	}
	key := [2]string{role, kind}
	if _, had := r.owned[key]; !had {
		r.owned[key], r.fresh = value, true
	}
	return true
}

// recordIn returns the first record in an address: its kind, which is the segment before it, and its value.
func (r *run) recordIn(path string) (kind, value string, ok bool) {
	values := strings.Split(strings.Trim(path, "/"), "/")
	for i, s := range strings.Split(strings.Trim(r.data.pattern(path), "/"), "/") {
		if i > 0 && i < len(values) && s == paramSegment {
			return singular(values[i-1]), values[i], true
		}
	}
	return "", "", false
}

// visitOwn visits the declared routes that no value opened yet with the records that each role created. It comes before
// the destructive actions, which put the data back.
func (r *run) visitOwn(ctx context.Context) error {
	r.fresh = false
	for _, declared := range r.in.Patterns {
		route := r.data.pattern(declared)
		if !r.triable(route) {
			continue
		}
		for _, role := range r.roles {
			kind, _, _ := r.recordIn(route)
			if _, ok := r.owned[[2]string{role.Name, kind}]; !ok || !r.loggedIn(role.Name) || r.limit() != "" {
				continue
			}
			if err := r.visitPattern(ctx, r.tabs[role.Name], role, route); err != nil {
				return err
			}
		}
	}
	return nil
}

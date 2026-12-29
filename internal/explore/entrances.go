package explore

import (
	"context"
	"fmt"
	"slices"
)

// An application may have one door for its customers and another one for its staff, each with its own form: who is
// refused at one is not a wrong user until the others have refused too (Fleure-Flower).

// otherEntrance tries the credentials of a role in the other logins that the code declares, and returns where they led,
// or nil when none takes them. It comes before any sign-up, which would give the role to a customer. A partial run
// tries them too: whatever it explores, the role has to enter. The doors that refused it stay in rec.
func (r *run) otherEntrance(ctx context.Context, tab Tab, role Role, rec *Login) (*item, error) {
	rec.Refused = []string{rec.Page}
	for _, path := range r.doors() {
		if slices.Contains(rec.Refused, r.data.pattern(path)) || r.startsLogin(path) {
			continue
		}
		page, err := r.open(ctx, tab, r.base.String()+path)
		if err != nil {
			return nil, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
		}
		form, ok := findLoginForm(page.Elements)
		door := r.data.pattern(pathOf(page.URL))
		if !ok || onlySignsUp(page.Elements) || slices.Contains(rec.Refused, door) {
			continue
		}
		if _, err := r.visitLogin(ctx, tab, role, page); err != nil {
			return nil, err
		}
		landing, err := r.sendLogin(ctx, tab, role, form, page)
		if err != nil {
			return nil, err
		}
		in, err := r.opened(ctx, tab, landing, page)
		if err != nil {
			return nil, err
		}
		if in {
			r.entrances[role.Name] = pathOf(page.URL)
			return r.enter(role, form, page, landing, *rec), nil
		}
		rec.Refused = append(rec.Refused, door)
	}
	return nil, nil
}

// entranceOf returns the address of the login that takes a role, or "" when none was found.
func (r *run) entranceOf(role string) string {
	if path := r.entrances[role]; path != "" {
		return path
	}
	return r.loginPath
}

func (r *run) isLogin(route string) bool {
	if r.loginPath != "" && route == r.data.pattern(r.loginPath) {
		return true
	}
	return slices.ContainsFunc(sortedKeys(r.entrances), func(role string) bool {
		return route == r.data.pattern(r.entrances[role])
	})
}

// ownEntrance opens the login that is known to be of a role, or returns the start page when none is.
func (r *run) ownEntrance(ctx context.Context, tab Tab, role Role, start Page) (Page, error) {
	if role.Page == "" {
		return start, nil
	}
	page, err := r.open(ctx, tab, r.base.String()+role.Page)
	if err != nil {
		return page, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	r.entrances[role.Name] = role.Page
	return page, nil
}

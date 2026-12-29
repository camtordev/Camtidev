package explore

import (
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// The exploration has nobody to tell it whether its result is right, but some results contradict each other, or what
// any system does. These doubts are found by comparing them, and never change the model: they are for the dev.

// sharedRoutes is how many routes two roles must have in common before seeing the same in all of them says something.
const sharedRoutes = 5

// RolesAlike returns the pairs of roles that signed in and got the same access to every route that both tried. A system
// has roles because they do different things, so one of the users probably does not have the role that it should: the
// admin of wde-online-shop had the menu of a customer.
func (r Report) RolesAlike() [][2]string {
	var roles []string
	for _, l := range r.Logins {
		if l.OK && l.Role != AnonymousRole && !slices.Contains(roles, l.Role) {
			roles = append(roles, l.Role)
		}
	}
	slices.Sort(roles)
	var out [][2]string
	for i, a := range roles {
		for _, b := range roles[i+1:] {
			if r.alike(a, b) {
				out = append(out, [2]string{a, b})
			}
		}
	}
	return out
}

func (r Report) alike(a, b string) bool {
	shared := 0
	for _, x := range r.Routes {
		first, ok := x.Access[a]
		second, too := x.Access[b]
		if !ok || !too {
			continue
		}
		if first != second {
			return false
		}
		shared++
	}
	return shared >= sharedRoutes
}

// deniedArea is how many routes under one first segment must be denied to say that the area is of another role.
const deniedArea = 3

// Areas returns, sorted, the first segments whose routes were denied to every role that tried them: the system has a
// role, such as the one of the staff, without a test user in config.yml. When nobody signed in, the login is the
// reason.
func (r Report) Areas() []string {
	if !slices.ContainsFunc(r.Logins, func(l Login) bool { return l.OK && l.Role != AnonymousRole }) {
		return nil
	}
	denied, open := map[string]int{}, map[string]bool{}
	for _, x := range r.Routes {
		area, _, _ := strings.Cut(strings.TrimPrefix(x.Route, "/"), "/")
		switch access := slices.Collect(maps.Values(x.Access)); {
		case slices.Contains(access, AccessAllowed):
			open[area] = true
		case slices.Contains(access, AccessDenied):
			denied[area]++
		}
	}
	var out []string
	for _, area := range sortedKeys(denied) {
		if area != "" && denied[area] >= deniedArea && !open[area] {
			out = append(out, "/"+area)
		}
	}
	return out
}

// NoWay returns, sorted, the routes of the published screens that some role opened and that no chain of actions reaches
// from where a person starts: the home page, the login and the page after it. The assistant cannot take anybody there.
func (r Report) NoWay(published model.Model) []string {
	ids := map[string]string{} // route -> screen
	for _, s := range published.Screens {
		if s.Method == "GET" {
			ids[s.Route] = s.ID
		}
	}
	reached := reachable(published, r.starts(ids))
	var out []string
	for _, x := range r.Routes {
		id, shown := ids[x.Route]
		opened := slices.Contains(slices.Collect(maps.Values(x.Access)), AccessAllowed)
		if shown && opened && !reached[id] {
			out = append(out, x.Route)
		}
	}
	slices.Sort(out)
	return out
}

// starts returns the screens where a person starts.
func (r Report) starts(ids map[string]string) []string {
	routes := []string{"/"}
	for _, l := range r.Logins {
		if u, err := url.Parse(l.URL); l.OK && err == nil {
			routes = append(routes, l.Page, pattern(u.Path))
		}
	}
	var out []string
	for _, route := range routes {
		if id, ok := ids[route]; ok {
			out = append(out, id)
		}
	}
	return out
}

func reachable(m model.Model, from []string) map[string]bool {
	screen := map[string]string{}
	for _, s := range m.States {
		screen[s.ID] = s.Screen
	}
	next := map[string][]string{}
	for _, t := range m.Transitions {
		next[screen[t.From]] = append(next[screen[t.From]], screen[t.To])
	}
	seen := map[string]bool{}
	for len(from) > 0 {
		id := from[0]
		from = from[1:]
		if !seen[id] {
			seen[id] = true
			from = append(from, next[id]...)
		}
	}
	return seen
}

// minAlike is from how many screens on it means something that they show the same.
const minAlike = 6

// PagesAlike returns how many screens show the same page as the most repeated one, and how many screens there are, when
// they are half of them or more; otherwise zero. No system is like that: it is a notice in place of the pages, such as
// a limit of requests, the mode of maintenance or a wall that asks for something.
func PagesAlike(m model.Model) (same, all int) {
	screens := map[string]map[string]bool{}
	seen := map[string]bool{}
	for _, s := range m.States {
		if s.Kind != model.StatePage || s.Fingerprint == "" {
			continue
		}
		if screens[s.Fingerprint] == nil {
			screens[s.Fingerprint] = map[string]bool{}
		}
		screens[s.Fingerprint][s.Screen] = true
		seen[s.Screen] = true
	}
	for _, of := range screens {
		same = max(same, len(of))
	}
	if same < minAlike || same*2 < len(seen) {
		return 0, len(seen)
	}
	return same, len(seen)
}

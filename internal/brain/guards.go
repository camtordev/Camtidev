package brain

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// The middleware of Laravel that decides who enters, by its alias or by the name of its class. The ones for guests
// decide it too, but protect nothing.
var (
	accessAlias = regexp.MustCompile(`(?i)^(auth|can|roles?|permission|role_or_permission|verified|signed)` +
		`(\.[a-z]+)?(:|$)|^password\.confirm`)
	accessClass = regexp.MustCompile(`^(Authenticate|Authorize|EnsureEmailIsVerified|RequirePassword|` +
		`ValidateSignature)\w*(:|$)|Admin`)
	guestClass = regexp.MustCompile(`(?i)^guest|RedirectIfAuthenticated`)
)

// accessGuards returns the middleware that protects a route from the full list that its framework applies, separated by
// commas, without the namespace of each class. "web" or "throttle" protect nothing.
func accessGuards(list string) []string {
	var out []string
	for _, m := range strings.Split(list, ",") {
		name := strings.TrimSpace(m[strings.LastIndexByte(m, '\\')+1:])
		if (accessAlias.MatchString(name) || accessClass.MatchString(name)) && !guestClass.MatchString(name) {
			out = append(out, name)
		}
	}
	return out
}

// screenGuards joins the guards of the code to the screens. A page and what is sent to its address share a node, so a
// guard that only the other method has says which one: anybody can read the articles that only a user can write, and
// without the method that page looked protected.
func (b *builder) screenGuards() {
	pages := map[string]bool{}
	for _, s := range b.m.Screens {
		if s.Method == http.MethodGet {
			pages[ScreenID(s.Route)] = true
			b.guardsOf(s, "")
		}
	}
	for _, s := range b.m.Screens {
		switch {
		case s.Method == http.MethodGet:
		case pages[ScreenID(s.Route)] && s.Method != "":
			b.guardsOf(s, " ("+s.Method+")")
		default:
			b.guardsOf(s, "")
		}
	}
}

// guardsOf joins the guards of the facts of s, with suffix the ones that its node does not have yet.
func (b *builder) guardsOf(s model.Screen, suffix string) {
	id := ScreenID(s.Route)
	for _, fid := range s.Facts {
		f := b.facts[fid]
		var guards []string
		switch f.Predicate {
		case "route.middleware":
			guards = strings.Split(f.Value, ",")
		case "route.middlewares":
			guards = accessGuards(f.Value)
		}
		for _, g := range guards {
			if g = strings.TrimSpace(g); g != "" && !slices.Contains(b.guards[id], g) {
				b.guard(id, g+suffix)
			}
		}
	}
}

func (b *builder) guard(screen, name string) {
	b.node("guard:"+name, KindGuard, map[string]any{"name": name})
	b.edge(screen, RelProtectedBy, "guard:"+name, nil)
	b.guards[screen] = append(b.guards[screen], name)
}

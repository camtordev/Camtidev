package explore

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/model"
)

// Explore implements Explorer. Roles are explored in name order; each one first logs in and
// follows the links from its landing page, then every known route it has not reached is visited
// directly, until no role has a known route left or a limit is reached.
func (c *Crawler) Explore(ctx context.Context, in Input) (*Result, error) {
	base, err := url.Parse(strings.TrimSuffix(in.BaseURL, "/"))
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("%w: base URL %q", ErrInvalidInput, in.BaseURL)
	}
	if c.deps.Browser == nil {
		return nil, fmt.Errorf("%w: no browser", ErrInvalidInput)
	}
	base.Host = plainHost(base)
	in.BaseURL = base.String()
	r := newRun(c, in, base)
	defer r.closeTabs(ctx)
	for _, role := range r.roles {
		if err := r.exploreRole(ctx, role); err != nil {
			return nil, err
		}
	}
	if err := r.exploreWithProvider(ctx); err != nil {
		return nil, err
	}
	if err := r.explorePublic(ctx); err != nil {
		return nil, err
	}
	if err := r.glanceGuests(ctx); err != nil {
		return nil, err
	}
	if err := r.phases(ctx); err != nil {
		return nil, err
	}
	// A guest page can lead to routes no role knew, so both repeat until the guests find nothing new.
	for seen := -1; seen != len(r.visited[AnonymousRole]); {
		seen = len(r.visited[AnonymousRole])
		if err := r.visitGuests(ctx); err != nil {
			return nil, err
		}
		if err := r.phases(ctx); err != nil {
			return nil, err
		}
	}
	if err := r.exploreRest(ctx); err != nil {
		return nil, err
	}
	return r.result(), nil
}

// exploreRest visits what no link led to: the declared routes with a parameter and the ones left for later. Then it
// checks which pages ask for a login.
func (r *run) exploreRest(ctx context.Context) error {
	if err := r.reenter(ctx); err != nil {
		return err
	}
	if err := r.visitPatterns(ctx); err != nil {
		return err
	}
	r.tried = true
	// What those pages lead to comes first; the routes left for later get what remains of the limits.
	if err := r.phases(ctx); err != nil {
		return err
	}
	r.later = nil
	if err := r.phases(ctx); err != nil {
		return err
	}
	if err := r.settle(ctx); err != nil {
		return err
	}
	if err := r.followMail(ctx); err != nil {
		return err
	}
	r.useCalls()
	if err := r.checkGuests(ctx); err != nil {
		return err
	}
	r.rec.dropUnproven()
	return nil
}

// phases visits the known routes, clicks their buttons, probes the forms found and runs the destructive actions found,
// until a pass finds nothing new: a probe or a destructive action can lead to new routes.
func (r *run) phases(ctx context.Context) error {
	for {
		if err := r.visitKnown(ctx); err != nil {
			return err
		}
		if r.crowded() {
			return nil // the routes to try come first, and then this goes on
		}
		next := r.nextPhase()
		if next == nil {
			return nil
		}
		if err := next(ctx); err != nil {
			return err
		}
	}
}

// nextPhase returns what to do now that the known pages have been seen, or nil when nothing is left.
func (r *run) nextPhase() func(context.Context) error {
	switch {
	case r.pagesWait():
		return r.runOpeners
	case len(r.left) > 0 && (r.formsDone == len(r.forms) || r.turns.clicksFirst()):
		return r.timed(&r.turns.clicks, r.expandNext)
	case len(r.left) > 0:
		return r.timed(&r.turns.forms, r.probeNext)
	case r.formsDone < len(r.forms):
		return r.probeForms
	case r.fresh:
		return r.visitOwn
	case r.destructDone < len(r.destructive):
		return r.runDestructive
	case len(r.repeated) > 0:
		return r.expandRepeated
	default:
		return nil
	}
}

// run is the state of one exploration.
type run struct {
	c         *Crawler
	in        Input
	base      *url.URL
	roles     []Role
	rec       *recorder
	report    Report
	began     time.Time
	deadline  time.Time
	maxStates int
	tabs      map[string]Tab
	known     map[string]*knownRoute
	visited   map[string]map[string]bool
	expanded  map[string]bool
	// left are the clicks that wait until the known pages have been seen (putoff.go).
	left []clicksLeft
	// turns is the time that the clicks and the forms have taken while both waited (turns.go).
	turns turns
	// repeated are the clicks that wait until the end, repeating says that they are being made, and clicks is what the
	// ones made so far have shown (repeats.go).
	repeated  []clicksLeft
	repeating bool
	clicks    clickedSoFar
	// owned are the records that each role created, by role and kind, and fresh says that there is a new one (own.go).
	owned map[[2]string]string
	fresh bool
	// slashed says that the application needs the slash at the end of its addresses, and slashTries counts the attempts
	// to find it out (open.go).
	slashed    bool
	slashTries int
	// held are the routes that failed when opened by themselves, and settled says that they no longer wait (bare.go).
	held    []heldVisit
	settled bool
	// turnedAway are the routes that sent a role to another page when opened without parameters (bare.go).
	turnedAway []heldVisit
	// menusOf are the links of the closed menus that each role already has (closedMenus).
	menusOf   map[string]map[string]bool
	forms     []form
	formSeen  map[string]bool
	formsDone int
	// probed are the forms already sent, by what makes another form equal to them (reuse.go).
	probed map[string]probedForm
	// emails are, by route, the first address that its page shows (emails.go).
	emails map[string]string
	// sent are the addresses of the submissions that the server accepted.
	sent map[string]bool
	// data are the path segments known to be data (datasegments.go).
	data dataValues
	// loginPath is where the login form was found, for the relogin after a destructive action.
	loginPath string
	// entrances are the logins of the roles that the first one did not take (entrances.go).
	entrances map[string]string
	// loginOpener is the control that opens the menu or dialog with the login form, or "".
	loginOpener string
	// down is true after a page kept failing at the gateway, so that the next one does not wait again.
	down bool
	// hung counts the pages in a row that did not answer.
	hung int
	// public says that the visitor without a session explores because no role could sign in (guests.go).
	public bool
	// failed are the technical failures of the pages that each action led to (commonerrors.go).
	failed map[string][]Problem
	// worked are the actions that led some role to a page without failures (rolefailures.go).
	worked map[string]bool
	// stuck are the addresses of the pages that did not answer.
	stuck map[string]bool
	// guests are the routes to see without a session (guests.go).
	guests map[string]bool
	// signedUp says that the sign-up of the visitor opened a session (newaccount.go).
	signedUp bool
	// destructive are the destructive actions found, run in their own phase (HU-EXP-04).
	destructive  []destructive
	destructSeen map[string]bool
	destructDone int
	destroying   bool
	// tried says that the declared routes with a parameter were already visited, so nothing is kept for them (room.go).
	tried bool
	// only are the normalized routes of a partial run; empty explores everything.
	only map[string]bool
	// later are the prefixes of the routes to visit after the rest (Input.Later).
	later []string
	// provider is the page where a visitor can sign in with a provider (provider_login.go).
	provider string
	// providerAt is, by role, the page where it signed in with a provider.
	providerAt map[string]string
	// session is what is known of the sessions that end in the middle of the run (session.go).
	session sessions
}

// knownRoute is a route found by a link or declared by the analysis.
type knownRoute struct {
	sample           string
	declared, linked bool
}

// item is a route to visit, with the page when it is already loaded and the action that leads to it.
type item struct {
	path, route, via string
	page             *Page
	// direct says that page was opened by its address, not from the interface.
	direct bool
}

func newRun(c *Crawler, in Input, base *url.URL) *run {
	r := &run{c: c, in: in, base: base, rec: newRecorder(base), tabs: map[string]Tab{},
		known: map[string]*knownRoute{}, visited: map[string]map[string]bool{}, expanded: map[string]bool{},
		menusOf: map[string]map[string]bool{}, entrances: map[string]string{},
		formSeen: map[string]bool{}, probed: map[string]probedForm{}, guests: map[string]bool{},
		destructSeen: map[string]bool{},
		providerAt:   map[string]string{}, session: newSessions(), stuck: map[string]bool{},
		emails: map[string]string{}, sent: map[string]bool{}, failed: map[string][]Problem{},
		worked: map[string]bool{}, owned: map[[2]string]string{}, clicks: newClickedSoFar()}
	r.roles = slices.Clone(in.Roles)
	if len(r.roles) == 0 {
		r.roles = []Role{{Name: AnonymousRole}}
	}
	slices.SortStableFunc(r.roles, func(a, b Role) int { return strings.Compare(a.Name, b.Name) })
	r.maxStates = maxStates(in, len(r.roles))
	timeout := in.Limits.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	r.began = c.deps.Clock.Now()
	r.deadline = r.began.Add(timeout)
	for _, role := range r.roles {
		r.rec.roles[role.Name] = model.RoleID(role.Name)
		r.visited[role.Name] = map[string]bool{}
	}
	r.only, r.later = onlyRoutes(in.Only), in.Later
	r.report.Partial = slices.Sorted(slices.Values(in.Only))
	for _, p := range in.Only {
		if !strings.Contains(p, "{") && !excluded(in.Exclude, p) {
			// The entry points of a partial run: the start page is usually not explored again.
			r.known[pattern(p)] = &knownRoute{sample: p, linked: true}
		}
	}
	for _, p := range in.Routes {
		if devTool.MatchString(p) || r.skip(pattern(p)) || endsSession.MatchString(p) {
			continue // opening a declared logout would end the session in the middle of the exploration
		}
		if excluded(in.Exclude, p) {
			r.addExcluded(p)
			continue
		}
		r.known[pattern(p)] = &knownRoute{sample: p, declared: true}
	}
	r.data = newDataValues(r.roles, in.Routes, in.Patterns...)
	r.data.complete = in.AllRoutes
	r.rec.data = r.data
	r.rec.signedIn = r.loggedIn
	return r
}

// limit returns the reason to stop, or "".
func (r *run) limit() string {
	switch {
	case len(r.rec.states) >= r.maxStates:
		return StopMaxStates
	case !r.c.deps.Clock.Now().Before(r.deadline):
		return StopTimeout
	default:
		return ""
	}
}

// stop records the reason and the route left pending for role.
func (r *run) stop(reason, role, route string) {
	r.report.Stopped = reason
	r.unseen(role, route)
}

// unseen leaves a route pending for role: nothing is known of its access.
func (r *run) unseen(role, route string) {
	if !slices.Contains(r.report.Pending, route) {
		r.report.Pending = append(r.report.Pending, route)
	}
	v := PendingVisit{Role: role, Route: route}
	if !slices.Contains(r.report.PendingVisits, v) {
		r.report.PendingVisits = append(r.report.PendingVisits, v)
	}
}

// exploreRole logs in and follows the links breadth first.
func (r *run) exploreRole(ctx context.Context, role Role) error {
	tab, err := r.c.deps.Browser.Open(ctx)
	if err != nil {
		return fmt.Errorf("%w: open tab: %w", ErrBrowser, err)
	}
	r.tabs[role.Name] = tab
	start, err := r.login(ctx, tab, role)
	if err != nil || start == nil {
		return err
	}
	queue := []item{*start}
	queued := map[string]bool{start.route: true}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if r.skip(it.route) || (r.isLater(it.route) && it.page == nil) {
			continue // a route left for later is known now, and visited with the known ones
		}
		if reason := r.limit(); reason != "" {
			r.stop(reason, role.Name, it.route)
			continue
		}
		links, err := r.visit(ctx, tab, role.Name, it)
		if err != nil {
			return err
		}
		for _, l := range links {
			if !queued[l.route] && !r.visited[role.Name][l.route] {
				queued[l.route] = true
				queue = append(queue, l)
			}
		}
	}
	return nil
}

// visitKnown visits directly every known route a role has not reached (CA-EXP-01.2). A visit can
// find new routes, so it repeats until nothing is left.
func (r *run) visitKnown(ctx context.Context) error {
	for changed := true; changed; {
		changed = false
		for _, role := range r.roles {
			tab, ok := r.tabs[role.Name]
			if !ok || !r.loggedIn(role.Name) {
				continue
			}
			visited, err := r.visitPending(ctx, tab, role.Name)
			if err != nil {
				return err
			}
			changed = changed || visited
		}
	}
	return nil
}

// visitPending visits the known routes role has not reached and reports whether it visited any.
func (r *run) visitPending(ctx context.Context, tab Tab, role string) (bool, error) {
	visited := false
	for _, route := range sortedKeys(r.known) {
		if r.visited[role][route] || r.skip(route) || r.isLater(route) {
			continue
		}
		if reason := r.limit(); reason != "" {
			r.stop(reason, role, route)
			continue
		}
		visited = true
		page, held, err := r.holds(ctx, tab, role, route)
		if err != nil {
			return visited, err
		}
		if held {
			continue
		}
		it := item{path: r.known[route].sample, route: route}
		if page.URL != "" {
			it.page, it.direct = &page, true
		}
		if _, err := r.visit(ctx, tab, role, it); err != nil {
			return visited, err
		}
	}
	return visited, nil
}

func (r *run) loggedIn(role string) bool {
	if role == AnonymousRole && r.public {
		return true
	}
	for _, l := range r.report.Logins {
		if l.Role == role {
			return l.OK
		}
	}
	return false
}

func (r *run) closeTabs(ctx context.Context) {
	for _, name := range sortedKeys(r.tabs) {
		if err := r.tabs[name].Close(context.WithoutCancel(ctx)); err != nil {
			r.c.deps.Logger.WarnContext(ctx, "close tab", "role", name, "error", err)
		}
	}
}

func (r *run) addExcluded(p string) {
	if !slices.Contains(r.report.Excluded, p) {
		r.report.Excluded = append(r.report.Excluded, p)
		slices.Sort(r.report.Excluded)
	}
}

// onlyRoutes normalizes the routes of a partial run.
func onlyRoutes(routes []string) map[string]bool {
	if routes == nil {
		return nil
	}
	out := make(map[string]bool, len(routes))
	for _, p := range routes {
		out[normalRoute(p)] = true
	}
	return out
}

// skip reports whether route is left alone: a partial run does not explore it, or it starts a login.
func (r *run) skip(route string) bool {
	if r.startsLogin(route) {
		return true
	}
	return r.only != nil && !r.only[normalRoute(route)]
}

// isLater reports whether route waits until the rest of the system was explored.
func (r *run) isLater(route string) bool {
	return slices.ContainsFunc(r.later, func(prefix string) bool {
		return route == prefix || strings.HasPrefix(route, strings.TrimSuffix(prefix, "/")+"/")
	})
}

// normalRoute replaces every data segment of a route pattern, whatever its name, by "{}".
func normalRoute(route string) string {
	parts := strings.Split(pattern(route), "/")
	for i, s := range parts {
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}

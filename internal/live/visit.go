package live

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

// Public is the role of a visitor without a session.
const Public = "public"

// maxClicks is how many buttons of one screen are tried to find what they open.
const maxClicks = 25

type visitor struct {
	opt    Options
	base   string
	router router
	res    *Result
	role   string
	login  string // login is the path where the user of the visit enters; empty looks for it.
	tab    *tab
	// records are the addresses of two records by route, and checked the routes whose title was compared.
	records map[string][]string
	checked map[string]bool
	landing atomic.Pointer[string]
}

// Explore visits the system without a session and then as each user.
func Explore(ctx context.Context, opt Options) (*Result, error) {
	u, err := url.Parse(opt.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("live: %q is not an address such as http://localhost:3000", opt.URL)
	}
	if opt.Max == 0 {
		opt.Max = 200
	}
	b, err := launch(ctx, opt.Chrome)
	if err != nil {
		return nil, err
	}
	defer b.close()
	v := &visitor{opt: opt, base: u.Scheme + "://" + u.Host, router: router{opt.Routes},
		records: map[string][]string{}, checked: map[string]bool{}, res: &Result{Home: map[string]string{},
			Pages:  map[string]*Page{},
			Access: map[string]map[string]int{}, Captures: map[string][]byte{}}}
	visit := ctx
	if opt.Limit > 0 {
		var cancel context.CancelFunc
		visit, cancel = context.WithTimeout(ctx, opt.Limit)
		defer cancel()
	}
	for _, user := range append([]User{{Role: Public}}, opt.Users...) {
		err := v.as(visit, b, user, u.Hostname())
		if err != nil && visit.Err() != nil && ctx.Err() == nil {
			v.res.Notes = append(v.res.Notes, "the time for the visit ended with the role "+user.Role+
				": there can be screens that were not seen")
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if len(v.res.Pages) == 0 {
		return nil, fmt.Errorf("live: nothing answered in %s", opt.URL)
	}
	return v.res, nil
}

// as visits the system with a session of its own as one user. A user who cannot enter is noted.
func (v *visitor) as(ctx context.Context, b *browser, user User, host string) error {
	tab, err := b.tab(ctx, host)
	if err != nil {
		return err
	}
	v.role, v.login, v.tab = user.Role, cmp.Or(user.Login, v.opt.Login), tab
	tab.proven = v.proven()
	defer func() {
		v.res.Blocked += int(tab.blocked.Load())
		v.avoid()
	}()
	if user.Role != Public {
		if err := v.enter(ctx, user); err != nil {
			if ctx.Err() != nil {
				return err
			}
			v.res.Notes = append(v.res.Notes, "the role "+user.Role+" could not enter: "+err.Error())
			return nil
		}
	}
	v.res.Roles = append(v.res.Roles, user.Role)
	return v.walk(ctx)
}

// proven returns what says whether an address can be opened. The entry of the system and its login always can: whoever
// uses it begins there.
func (v *visitor) proven() func(string) bool {
	if v.opt.Copy {
		return nil
	}
	all := router{slices.Sorted(maps.Keys(v.opt.Reads))}
	login := v.login
	return func(p string) bool {
		if p == "" || p == "/" || login != "" && p == login ||
			slices.Contains(logins, strings.TrimSuffix(p, "/")) {
			return true
		}
		if here := v.landing.Load(); here != nil && *here == p {
			return true
		}
		route := all.of(p)
		return v.opt.Reads[route] && !risky.MatchString(p)
	}
}

// avoid notes the addresses that the tab did not open.
func (v *visitor) avoid() {
	v.tab.mu.Lock()
	defer v.tab.mu.Unlock()
	for p := range v.tab.avoided {
		if route := v.router.of(p); !slices.Contains(v.res.Avoided, route) {
			v.res.Avoided = append(v.res.Avoided, route)
		}
	}
	slices.Sort(v.res.Avoided)
}

// logins are the usual paths of a login.
var logins = []string{"/login", "/signin", "/sign-in", "/auth/login", "/accounts/login", "/users/sign_in",
	"/user/login", "/admin/login"}

func (v *visitor) fixed(s string) bool { return v.opt.Fixed != nil && v.opt.Fixed(s) }

func (v *visitor) address(p string) string { return v.base + p }

var loginLink = regexp.MustCompile(`(?i)log[-_ ]?in|sign[-_ ]?in|iniciar|ingresar|entrar|acceder|acceso|auth`)

// fill writes the user and the password in the form that has a password, and sends it.
const fill = `((user, password) => { const p = [...document.querySelectorAll("input[type=password]")].find(` +
	`e => e.offsetParent); if (!p) return false;
const all = [...(p.form || document).querySelectorAll("input")], ` +
	`u = all.slice(0, all.indexOf(p))` +
	`.reverse().find(e => ["text","email","tel",""].includes(e.type) && e.offsetParent);
const set = (e, v) => { e.focus(); ` +
	`Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(e, v); ` +
	`e.dispatchEvent(new Event("input", {bubbles: true})); e.dispatchEvent(new Event("change", {bubbles: true})) };
if (u) set(u, user); set(p, password);
const b = [...(p.form || document).querySelectorAll("button,input[type=submit]")].` +
	`find(e => e.offsetParent && (e.type === "submit" || !p.form));
setTimeout(() => b ? b.click() : p.form && p.form.requestSubmit(), 0); return true })`

const asksPassword = `!![...document.querySelectorAll("input[type=password]")].find(e => e.offsetParent)`

func (v *visitor) enter(ctx context.Context, u User) error {
	places := []string{v.login}
	if v.login == "" {
		places = append([]string{"/"}, logins...)
		for _, r := range v.opt.Routes {
			if loginLink.MatchString(r) && !strings.Contains(r, "{") && !slices.Contains(places, r) {
				places = append(places, r)
			}
		}
	}
	for _, p := range places {
		if _, err := v.tab.visit(ctx, v.address(p)); errors.Is(err, errNotProven) {
			continue
		} else if err != nil {
			return err
		}
		var asks bool
		if err := v.tab.eval(ctx, asksPassword, &asks); err != nil || !asks {
			continue
		}
		// The writes pass only from here until the answer of the login.
		v.tab.open.Store(true)
		err := v.tab.eval(ctx, fmt.Sprintf("%s(%q, %q)", fill, u.User, u.Password), nil)
		v.tab.settle(ctx)
		v.tab.settle(ctx)
		v.tab.open.Store(false)
		if err != nil {
			return err
		}
		if err := v.tab.eval(ctx, asksPassword, &asks); err != nil {
			return err
		}
		if asks {
			return errors.New("the system did not accept the user or the password")
		}
		return nil
	}
	return errors.New("no screen asks for a password; give the path of the login")
}

// walk visits every screen that the role can reach, by the links and by the routes of the code.
func (v *visitor) walk(ctx context.Context) error {
	todo := []string{"/"}
	v.res.Home[v.role] = "/"
	for _, r := range v.opt.Routes {
		if !strings.Contains(r, "{") && !risky.MatchString(r) {
			todo = append(todo, r)
		}
	}
	if v.role != Public { // The screen where the login leaves the user comes first.
		var here string
		if err := v.tab.eval(ctx, "location.pathname", &here); err == nil {
			todo = append([]string{here}, todo...)
			v.landing.Store(&here) // the login itself opened it
			v.res.Home[v.role] = v.router.of(here)
		}
	}
	times := map[string]int{}
	for n := 0; len(todo) > 0; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := todo[0]
		todo = todo[1:]
		route := v.router.of(p)
		if times[route] > 0 {
			continue
		}
		if len(times) >= v.opt.Max {
			v.res.Notes = append(v.res.Notes, fmt.Sprintf("the role %s has more screens than the limit of %d", v.role,
				v.opt.Max))
			return nil
		}
		times[route]++
		links, err := v.screen(ctx, p, route)
		if err != nil {
			return err
		}
		todo = append(todo, links...)
	}
	for _, route := range slices.Sorted(maps.Keys(times)) {
		v.checkTitle(ctx, route)
	}
	return nil
}

// screen records one screen and returns the links that it has.
func (v *visitor) screen(ctx context.Context, p, route string) ([]string, error) {
	status, err := v.tab.visit(ctx, v.address(p))
	if errors.Is(err, errNotProven) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := v.tab.look(ctx)
	if err != nil || !s.HTML { // It is not a page: a download, a script or an image.
		return nil, nil
	}
	if status = v.access(p, route, status, s); status != 0 && status != 200 {
		return []string{s.Path}, nil
	}
	pg := v.res.Pages[route]
	if pg == nil {
		pg = &Page{Path: route, Title: s.Title, Capture: v.name(route, "")}
		v.res.Pages[route] = pg
		if err := v.shoot(ctx, pg.Capture); err != nil {
			return nil, err
		}
	}
	v.remember(route, p)
	pg.add(v.elements(s, "", pg.Capture), fieldsOf(s, "", pg.Capture))
	links := v.links(s)
	more, err := v.clicks(ctx, p, route, pg, s)
	return append(links, more...), err
}

// access notes what the role got from a route and returns that status: being sent to another screen is a 302, or a
// 401 when that screen asks for a password.
func (v *visitor) access(p, route string, status int, s seen) int {
	if v.res.Access[route] == nil {
		v.res.Access[route] = map[string]int{}
	}
	if status >= 200 && status < 300 && !strings.HasPrefix(p, "/#") && v.router.of(s.Path) != route {
		status = 302
		if s.Asks {
			status = 401
		}
	}
	v.res.Access[route][v.role] = status
	if p == "/" && v.role == Public {
		v.res.Home[Public] = v.router.of(s.Path)
	}
	return status
}

// links are the addresses of the system that the links of a screen lead to, without the ones that look like a change.
func (v *visitor) links(s seen) []string {
	var links []string
	for _, e := range s.Elements {
		if to, ok := inside(s.Origin, e.Href); ok && e.Href != "" && !risky.MatchString(to) &&
			!risky.MatchString(e.Name) {
			links = append(links, to)
			v.remember(v.router.of(to), to)
		}
	}
	return links
}

// remember keeps the address of two records of each screen that shows one.
func (v *visitor) remember(route, p string) {
	if strings.Contains(route, "{") && len(v.records[route]) < 2 && !slices.Contains(v.records[route], p) {
		v.records[route] = append(v.records[route], p)
	}
}

// checkTitle leaves out a title that is data: one that changes with the record, or that nobody can compare and the
// code does not have.
func (v *visitor) checkTitle(ctx context.Context, route string) {
	pg := v.res.Pages[route]
	if pg == nil || pg.Title == "" || !strings.Contains(route, "{") || v.checked[route] {
		return
	}
	v.checked[route] = true
	if len(v.records[route]) < 2 {
		if !v.fixed(pg.Title) {
			pg.Title = ""
		}
		return
	}
	for _, p := range v.records[route] {
		_, err := v.tab.visit(ctx, v.address(p))
		if err != nil {
			return
		}
		if s, err := v.tab.look(ctx); err != nil || s.Title != pg.Title {
			pg.Title = ""
			return
		}
	}
}

// clicks presses the buttons that send nothing, to find the dialogs, the tabs and the screens that they open.
func (v *visitor) clicks(ctx context.Context, p, route string, pg *Page, s seen) ([]string, error) {
	var links []string
	done := map[string]bool{}
	dirty := false
	for _, e := range s.Elements {
		key := e.Role + ":" + e.Name
		if !clickable(e) || done[key] || len(done) >= maxClicks {
			continue
		}
		done[key] = true
		if dirty {
			if _, err := v.tab.visit(ctx, v.address(p)); err != nil {
				return links, err
			}
			if _, err := v.tab.look(ctx); err != nil {
				return links, nil
			}
		}
		dirty = true
		if err := v.press(ctx, e.Index); err != nil {
			continue
		}
		now, err := v.tab.look(ctx)
		if err != nil || (now.Text == s.Text && now.Path == s.Path && !now.Dialog) {
			continue
		}
		if err := v.opened(ctx, route, pg, e.Role, e.Name, now, &links); err != nil {
			return links, err
		}
	}
	return links, nil
}

// clickable tells whether a button can be tried: it is not a link, it sends nothing and its name changes nothing.
func clickable(e seenElement) bool {
	return (e.Href == "" || e.Role == "tab") && !e.Submit && e.Name != "" && !risky.MatchString(e.Name)
}

// opened records what a click showed: another screen, whose address is added to links, or a state of the same one.
func (v *visitor) opened(ctx context.Context, route string, pg *Page, role, name string, now seen,
	links *[]string) error {
	if to := v.router.of(now.Path); to != route {
		*links = append(*links, now.Path)
		pg.leads(role, name, to)
		return nil
	}
	return v.state(ctx, route, pg, role, name, now)
}

// press clicks an element; while its answer comes, the page only gets what is proven.
func (v *visitor) press(ctx context.Context, index int) error {
	v.tab.clicking.Store(true)
	defer v.tab.clicking.Store(false)
	err := v.tab.eval(ctx, fmt.Sprintf("(e => { if (e) e.click(); return true })(window.__bunji[%d])", index), nil)
	v.tab.settle(ctx)
	return err
}

func (v *visitor) state(ctx context.Context, route string, pg *Page, role, name string, now seen) error {
	if !v.fixed(name) && v.opt.Fixed != nil {
		return nil // The name of the button is data.
	}
	st := State{Name: name, Kind: "section", Title: name, OpenedBy: role + ":" + name, Capture: v.name(route, name)}
	if role == "tab" {
		st.Kind = "tab"
	}
	if now.Dialog {
		st.Kind, st.Title = "modal", now.Title
	}
	if !slices.ContainsFunc(pg.States, func(x State) bool { return x.Name == name }) {
		if err := v.shoot(ctx, st.Capture); err != nil {
			return err
		}
		pg.States = append(pg.States, st)
	}
	pg.add(v.elements(now, name, st.Capture), fieldsOf(now, name, st.Capture))
	return nil
}

// add joins what a role sees with what the others saw. What a state shows and the screen already had is not repeated.
func (p *Page) add(es []Element, fs []Field) {
	for _, e := range es {
		i := slices.IndexFunc(p.Elements, func(x Element) bool {
			return x.Role == e.Role && x.Name == e.Name && (x.State == e.State || x.State == "")
		})
		if i < 0 {
			p.Elements = append(p.Elements, e)
		} else if !slices.Contains(p.Elements[i].Roles, e.Roles[0]) {
			p.Elements[i].Roles = append(p.Elements[i].Roles, e.Roles[0])
		}
	}
	for _, f := range fs {
		if !slices.ContainsFunc(p.Fields, func(x Field) bool { return x.Name == f.Name }) {
			p.Fields = append(p.Fields, f)
		}
	}
}

func (p *Page) leads(role, name, to string) {
	for i := range p.Elements {
		if p.Elements[i].Role == role && p.Elements[i].Name == name {
			p.Elements[i].GoesTo = to
		}
	}
}

var notName = regexp.MustCompile(`[^a-z0-9]+`)

func (v *visitor) name(route, state string) string {
	n := strings.Trim(notName.ReplaceAllString(strings.ToLower(route+" "+state), "-"), "-")
	if n == "" {
		n = "home"
	}
	return n + ".png"
}

func (v *visitor) shoot(ctx context.Context, name string) error {
	if _, ok := v.res.Captures[name]; ok {
		return nil
	}
	png, err := v.tab.capture(ctx, v.opt.Full)
	if err != nil {
		return err
	}
	v.res.Captures[name] = png
	return nil
}

package explore

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/camtordev/bunji/internal/model"
)

// errNoLoginForm reports a role whose login form was not found.
var errNoLoginForm = errors.New("no login form with a password field")

// loginForm is the login form found among the elements of a page.
type loginForm struct {
	user, password, submit Element
	// more are the other passwords that the login asks for; they get the same one.
	more []Element
	// submitOrdinal tells apart elements with the same role and name, as the model does.
	submitOrdinal int
}

// login opens the start page and logs role in through the interface (CA-EXP-01.1). The pages seen
// before and after the login are recorded; it returns the landing page as the start of the
// walk, or nil when the login failed. The anonymous role starts at the start page.
func (r *run) login(ctx context.Context, tab Tab, role Role) (*item, error) {
	page, err := r.open(ctx, tab, r.base.String()+"/")
	if err != nil {
		return nil, fmt.Errorf("%w: visit start page: %w", ErrBrowser, err)
	}
	if role.Name == AnonymousRole && role.Login == "" {
		r.report.Logins = append(r.report.Logins, Login{Role: role.Name, OK: true, URL: r.rec.relative(page.URL)})
		route := r.data.pattern(pathOf(page.URL))
		return &item{path: pathOf(page.URL), route: route, page: &page}, nil
	}
	rec := Login{Role: role.Name, Login: role.Login}
	if role.Login == "" && r.provider != "" { // the page may also have a form with a password, for who has one
		if page, err = r.open(ctx, tab, r.base.String()+r.provider); err != nil {
			return nil, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
		}
		return r.signInWithProvider(ctx, tab, role, page, rec)
	}
	if page, err = r.ownEntrance(ctx, tab, role, page); err != nil {
		return nil, err
	}
	if !page.hasPassword() || onlySignsUp(page.Elements) {
		if page, err = r.loginPage(ctx, tab, page); err != nil {
			return nil, err
		}
	}
	form, ok := findLoginForm(page.Elements)
	if !ok {
		return r.signInWithProvider(ctx, tab, role, page, rec)
	}
	if r.loginPath == "" || role.Page == "" {
		r.loginPath = pathOf(page.URL)
	}
	if _, err := r.visitLogin(ctx, tab, role, page); err != nil {
		return nil, err
	}
	return r.submitLogin(ctx, tab, role, form, page, rec)
}

// visitLogin records the page of a login, that everybody sees.
func (r *run) visitLogin(ctx context.Context, tab Tab, role Role, page Page) ([]item, error) {
	route := r.data.pattern(pathOf(page.URL))
	r.rec.screen(route).public = true
	return r.visit(ctx, tab, role.Name, item{path: pathOf(page.URL), route: route, page: &page})
}

// credentials fills a login form for a role.
func credentials(form loginForm, role Role) []Fill {
	fills := []Fill{{Selector: form.user.Selector, Value: role.Login},
		{Selector: form.password.Selector, Value: role.Password}}
	for _, e := range form.more {
		fills = append(fills, Fill{Selector: e.Selector, Value: role.Password})
	}
	return fills
}

// loginPage finds the login form when the start page has none: the configured login path, then the login links
// of the start page (a public home page such as flasky's "Hello, Stranger!" links to /auth/login), then the
// default login path, then the declared routes that name a login. Without any, it returns
// the first of those pages that signs in with a provider, or the start page. A form that creates users is only
// taken for the login when nothing else is: the login of some systems asks for more than usual.
func (r *run) loginPage(ctx context.Context, tab Tab, start Page) (Page, error) {
	tries, declared := r.loginTries(start)
	var provider, signUp *Page
	keep := func(page Page) {
		if signUp == nil && page.hasPassword() {
			signUp = &page
		}
		if provider == nil && r.in.ProviderLogin && r.providerControl(page.Elements) >= 0 {
			provider = &page
		}
	}
	keep(start)
	for i, u := range tries {
		if provider != nil && i >= declared {
			break // the start page or its links already lead to a login
		}
		page, err := r.open(ctx, tab, u)
		if err != nil {
			return page, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
		}
		if r.takesLogin(page, i) {
			return page, nil
		}
		keep(page)
	}
	if found := cmp.Or(provider, signUp); found != nil {
		return r.openAgain(ctx, tab, *found)
	}
	return r.closedLogin(ctx, tab, start)
}

// takesLogin reports whether a page that was tried has the login. The first address, when the dev declares it, is
// believed; in the others a form that only creates users is not one.
func (r *run) takesLogin(page Page, try int) bool {
	declaredByDev := r.in.LoginPath != "" && try == 0
	return page.hasPassword() && (declaredByDev || !onlySignsUp(page.Elements))
}

// openAgain goes back to the page of a form that was found, since the tab went on to the others.
func (r *run) openAgain(ctx context.Context, tab Tab, found Page) (Page, error) {
	if !found.hasPassword() {
		return found, nil
	}
	page, err := r.open(ctx, tab, found.URL)
	if err != nil {
		return page, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	return page, nil
}

// loginTries returns the addresses that may be the login, and how many of them come before the declared routes.
func (r *run) loginTries(start Page) (tries []string, linked int) {
	if r.in.LoginPath != "" {
		tries = append(tries, r.base.String()+r.in.LoginPath)
	}
	tries = append(tries, r.loginLinks(start.Elements)...)
	tries = append(tries, r.base.String()+DefaultLoginPath)
	linked = len(tries)
	for _, p := range r.loginRoutes() {
		if u := r.base.String() + p; !slices.Contains(tries, u) {
			tries = append(tries, u)
		}
	}
	return tries, linked
}

// loginWords name a link to the login page, in its text or its address.
var loginWords = regexp.MustCompile(
	`(?i)\b(log ?in|sign ?in|iniciar sesi[oó]n|entrar|ingresar|acceder)\b|login|signin|sign_in|sign-in`)

// maxLoginLinks is how many links of the start page are opened to find the login.
const maxLoginLinks = 3

// loginLinks returns the addresses of the first links of the system whose text or address names the login page. There
// may be several: the "SIGN IN" of E-Shop is its sign-up, next to its "LOG IN". The start of a
// provider login is not one: opening it signs its test user in.
func (r *run) loginLinks(elements []Element) []string {
	var out []string
	for _, e := range elements {
		if e.Role != "link" || e.Href == "" || !loginWords.MatchString(e.Name+" "+e.Href) {
			continue
		}
		u, err := r.base.Parse(e.Href)
		if err != nil || u.Host != r.base.Host || r.startsLogin(u.Path) {
			continue
		}
		if !slices.Contains(out, u.String()) && len(out) < maxLoginLinks {
			out = append(out, u.String())
		}
	}
	return out
}

// submitLogin fills the form of page with the credentials, submits it and records the transition from the
// login state to the landing page.
func (r *run) submitLogin(ctx context.Context, tab Tab, role Role, form loginForm, page Page,
	rec Login) (*item, error) {
	loginRoute := r.data.pattern(pathOf(page.URL))
	landing, err := r.sendLogin(ctx, tab, role, form, page)
	if err != nil {
		return nil, err
	}
	if landing, err = r.lateLanding(ctx, tab, landing); err != nil {
		return nil, err
	}
	r.learnNames(loginRoute, []Element{form.user, form.password}, credentials(form, role), landing.Requests)
	if in, err := r.opened(ctx, tab, landing, page); err != nil || in {
		if err != nil {
			return nil, err
		}
		return r.enter(role, form, page, landing, rec), nil
	}
	rec.Page, rec.URL = loginRoute, r.rec.relative(landing.URL)
	if !rec.SignedUp && captcha(page, form) == "" {
		if in, err := r.otherEntrance(ctx, tab, role, &rec); err != nil || in != nil {
			return in, err
		}
		again, err := r.signUpRole(ctx, tab, role, page)
		if err != nil {
			return nil, err
		}
		if form, ok := findLoginForm(again.Elements); ok {
			rec.SignedUp = true
			return r.submitLogin(ctx, tab, role, form, again, rec)
		}
	}
	rec.Error = fmt.Sprintf("login rejected: %s at %s", statusText(landing.Status), rec.URL)
	if what := captcha(page, form); what != "" {
		rec.Error = fmt.Sprintf("the login at %s asks for a captcha (%s) that cannot be solved automatically: "+
			"turn it off to explore this role", loginRoute, what)
	}
	r.report.Logins = append(r.report.Logins, rec)
	submit := submitAction(r.rec.firstState[[2]string{role.Name, loginRoute}], form)
	reqs := r.rec.requests(role.Name, submit, landing.Requests)
	r.rec.claim(submit, "login:"+role.Name, "rejected", reqs...)
	return nil, nil
}

// sendLogin submits the credentials. A server that breaks down with them did not refuse them, as a busy one does with
// the first login, so they are sent once more: without its session a role loses all its pages (SafeZone).
func (r *run) sendLogin(ctx context.Context, tab Tab, role Role, form loginForm, page Page) (Page, error) {
	landing, err := tab.Submit(ctx, credentials(form, role), form.submit.Selector)
	if err != nil {
		return landing, fmt.Errorf("%w: submit login: %w", ErrBrowser, err)
	}
	if landing.Status == http.StatusTooManyRequests {
		return r.waitForLogin(ctx, tab, role, page, landing)
	}
	if landing.Status < 500 || r.data.pattern(pathOf(landing.URL)) != r.data.pattern(pathOf(page.URL)) {
		return landing, nil
	}
	r.c.deps.Logger.WarnContext(ctx, "the server failed at the login, trying again", "role", role.Name,
		"status", landing.Status)
	return r.sendAgain(ctx, tab, role, page, landing)
}

// sendAgain opens the login once more and submits the credentials; without a form it returns the answer that it had.
func (r *run) sendAgain(ctx context.Context, tab Tab, role Role, page, landing Page) (Page, error) {
	again, err := r.open(ctx, tab, page.URL)
	if err != nil {
		return again, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	if form, ok := findLoginForm(again.Elements); ok {
		if landing, err = tab.Submit(ctx, credentials(form, role), form.submit.Selector); err != nil {
			return landing, fmt.Errorf("%w: submit login: %w", ErrBrowser, err)
		}
	}
	return landing, nil
}

// How long a login waits when the application limits the attempts, as better-auth does with three in ten seconds, and
// how many times.
const (
	limitPause = 15 * time.Second
	limitTries = 4
)

// waitForLogin submits the credentials again after a pause when the application answered that there were too many
// logins: one for each role, one after the other, look like an attack (Health-Care).
func (r *run) waitForLogin(ctx context.Context, tab Tab, role Role, page, landing Page) (Page, error) {
	for try := 0; try < limitTries && landing.Status == http.StatusTooManyRequests; try++ {
		if err := r.c.deps.Pause(ctx, limitPause); err != nil {
			return landing, err
		}
		var err error
		if landing, err = r.sendAgain(ctx, tab, role, page, landing); err != nil {
			return landing, err
		}
	}
	return landing, nil
}

// enter records a login that opened the session and returns the page where it led.
func (r *run) enter(role Role, form loginForm, page, landing Page, rec Login) *item {
	loginRoute := r.data.pattern(pathOf(page.URL))
	loginState := r.rec.firstState[[2]string{role.Name, loginRoute}]
	submit := submitAction(loginState, form)
	rec.OK, rec.Page, rec.URL, rec.Refused = true, loginRoute, r.rec.relative(landing.URL), nil
	r.report.Logins = append(r.report.Logins, rec)
	route := r.data.pattern(pathOf(landing.URL))
	r.rec.edges = append(r.rec.edges, edge{role: role.Name, from: loginState, action: submit, route: route})
	return &item{path: pathOf(landing.URL), route: route, via: submit, page: &landing}
}

// entered reports whether a login opened the session: the landing page answers and asks for no password. Its failed
// requests are not a rejected login: a sandbox without Internet makes every CDN asset fail, and those failures mark the
// screen "with errors" (CA-EXP-05.1), not the session. A page of the system that fails (HTTP 5xx) after the login is a
// defect of that page, recorded as such: the session is open and the rest is explored.
func (r *run) entered(landing Page, loginRoute string) bool {
	broken := landing.Status >= 500 && r.data.pattern(pathOf(landing.URL)) != loginRoute
	return (landing.Status < 400 || broken) && !landing.hasPassword()
}

// opened reports whether a login sent from page opened the session. An application may send its users to a home that
// it does not have, or that this one cannot see: that refuses the home, not the login. The page of the login tells
// it, since it asks again for the password only to who has no session (valoria-parfume-ecommerce).
//
// The same is asked when the browser stays at the login without a password in sight: a login in two steps hides it to
// say that the user does not exist (Health-Care), and one that shows the system at its own address does not ask again.
func (r *run) opened(ctx context.Context, tab Tab, landing, page Page) (bool, error) {
	route := r.data.pattern(pathOf(page.URL))
	stays := r.data.pattern(pathOf(landing.URL)) == route
	if r.entered(landing, route) && !stays {
		return true, nil
	}
	leaving := stays && redirects(landing)
	if !undecided(landing, stays, leaving) {
		return false, nil
	}
	if stays && !leaving && landing.usedSession() {
		return true, nil // opening the address again would lose a session that only the memory of the page keeps
	}
	again, err := r.open(ctx, tab, page.URL)
	if err != nil {
		return false, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	again = r.openedLogin(ctx, tab, again)
	// A home that breaks says nothing of the session; a page of the login that breaks does not say it is open.
	works := again.Status < http.StatusInternalServerError || r.data.pattern(pathOf(again.URL)) != route
	return !again.hasPassword() && !again.TimedOut && works, nil
}

// redirects reports whether the answer was a redirection that the page, read too soon, had not followed yet (Turbo): it
// still shows the form.
func redirects(landing Page) bool {
	return landing.Status >= http.StatusMultipleChoices && landing.Status < http.StatusBadRequest
}

// undecided reports whether only opening the page of the login again tells if the session was opened: it stays at its
// address without asking for the password, or is leaving it, or goes to a page that is not there or is not allowed.
func undecided(landing Page, stays, leaving bool) bool {
	if stays {
		return landing.Status < http.StatusBadRequest && (leaving || !landing.hasPassword())
	}
	return !landing.hasPassword() &&
		(landing.Status == http.StatusNotFound || landing.Status == http.StatusForbidden)
}

// submitAction returns the ID of the submit action of the login state.
func submitAction(state string, form loginForm) string {
	elm := model.ElementID(state, form.submit.Role, form.submit.Name, form.submitOrdinal)
	return model.ActionID(elm, model.ActionSubmit)
}

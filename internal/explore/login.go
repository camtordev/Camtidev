package explore

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// errNoLoginForm reports a role whose login form was not found.
var errNoLoginForm = errors.New("no login form with a password field")

// loginForm is the login form found among the elements of a page.
type loginForm struct {
	user, password, submit Element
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
	if !page.hasPassword() {
		if page, err = r.loginPage(ctx, tab, page); err != nil {
			return nil, err
		}
	}
	form, ok := findLoginForm(page.Elements)
	if !ok {
		return r.signInWithProvider(ctx, tab, role, page, rec)
	}
	r.loginPath = pathOf(page.URL)
	loginRoute := r.data.pattern(pathOf(page.URL))
	r.rec.screen(loginRoute).public = true
	loginItem := item{path: pathOf(page.URL), route: loginRoute, page: &page}
	if _, err := r.visit(ctx, tab, role.Name, loginItem); err != nil {
		return nil, err
	}
	return r.submitLogin(ctx, tab, role, form, page, rec)
}

// loginPage finds the login form when the start page has none: the configured login path, then the login link
// of the start page (a public home page such as flasky's "Hello, Stranger!" links to /auth/login), then the
// default login path, then the declared routes that name a login. Without any, it returns
// the first of those pages that signs in with a provider, or the start page.
func (r *run) loginPage(ctx context.Context, tab Tab, start Page) (Page, error) {
	var tries []string
	if r.in.LoginPath != "" {
		tries = append(tries, r.base.String()+r.in.LoginPath)
	}
	if link := r.loginLink(start.Elements); link != "" {
		tries = append(tries, link)
	}
	tries = append(tries, r.base.String()+DefaultLoginPath)
	declared := len(tries)
	for _, p := range r.loginRoutes() {
		if u := r.base.String() + p; !slices.Contains(tries, u) {
			tries = append(tries, u)
		}
	}
	page, provider := start, start
	found := r.in.ProviderLogin && r.providerControl(start.Elements) >= 0
	for i, u := range tries {
		if found && i >= declared {
			break // the start page or its links already lead to a login
		}
		var err error
		if page, err = r.open(ctx, tab, u); err != nil {
			return page, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
		}
		if page.hasPassword() {
			return page, nil
		}
		if !found && r.in.ProviderLogin && r.providerControl(page.Elements) >= 0 {
			provider, found = page, true
		}
	}
	return provider, nil
}

// loginWords name a link to the login page, in its text or its address.
var loginWords = regexp.MustCompile(
	`(?i)\b(log ?in|sign ?in|iniciar sesi[oó]n|entrar|ingresar|acceder)\b|login|signin|sign_in|sign-in`)

// loginLink returns the address of the first link of the system whose text or address names the login page.
func (r *run) loginLink(elements []Element) string {
	for _, e := range elements {
		if e.Role != "link" || e.Href == "" || !loginWords.MatchString(e.Name+" "+e.Href) {
			continue
		}
		u, err := r.base.Parse(e.Href)
		if err == nil && u.Host == r.base.Host {
			return u.String()
		}
	}
	return ""
}

// submitLogin fills the form of page with the credentials, submits it and records the transition from the
// login state to the landing page.
func (r *run) submitLogin(ctx context.Context, tab Tab, role Role, form loginForm, page Page,
	rec Login) (*item, error) {
	loginRoute := r.data.pattern(pathOf(page.URL))
	fills := []Fill{{Selector: form.user.Selector, Value: role.Login}, {Selector: form.password.Selector,
		Value: role.Password}}
	landing, err := tab.Submit(ctx, fills, form.submit.Selector)
	if err != nil {
		return nil, fmt.Errorf("%w: submit login: %w", ErrBrowser, err)
	}
	loginState := r.rec.firstState[[2]string{role.Name, loginRoute}]
	submit := submitAction(loginState, form)
	rec.URL = r.rec.relative(landing.URL)
	// A login succeeds when the landing page answers and asks for no password. Its failed requests are not a
	// rejected login: a sandbox without Internet makes every CDN asset fail, and those failures mark the screen
	// "with errors" (CA-EXP-05.1), not the session.
	// A page of the system that fails (HTTP 5xx) after the login is a defect of that page, recorded as such: the
	// session is open and the rest is explored.
	broken := landing.Status >= 500 && r.data.pattern(pathOf(landing.URL)) != loginRoute
	rec.OK = (landing.Status < 400 || broken) && !landing.hasPassword()
	if !rec.OK && !rec.SignedUp && captcha(page, form) == "" {
		again, err := r.signUpRole(ctx, tab, role, page)
		if err != nil {
			return nil, err
		}
		if form, ok := findLoginForm(again.Elements); ok {
			rec.SignedUp = true
			return r.submitLogin(ctx, tab, role, form, again, rec)
		}
	}
	if !rec.OK {
		rec.Error = fmt.Sprintf("login rejected: %s at %s", statusText(landing.Status), rec.URL)
		if what := captcha(page, form); what != "" {
			rec.Error = fmt.Sprintf("the login at %s asks for a captcha (%s) that cannot be solved automatically: "+
				"turn it off to explore this role", loginRoute, what)
		}
		r.report.Logins = append(r.report.Logins, rec)
		reqs := r.rec.requests(role.Name, submit, landing.Requests)
		r.rec.claim(submit, "login:"+role.Name, "rejected", reqs...)
		return nil, nil
	}
	r.report.Logins = append(r.report.Logins, rec)
	route := r.data.pattern(pathOf(landing.URL))
	r.rec.edges = append(r.rec.edges, edge{role: role.Name, from: loginState, action: submit, route: route})
	return &item{path: pathOf(landing.URL), route: route, via: submit, page: &landing}, nil
}

// submitAction returns the ID of the submit action of the login state.
func submitAction(state string, form loginForm) string {
	elm := model.ElementID(state, form.submit.Role, form.submit.Name, form.submitOrdinal)
	return model.ActionID(elm, model.ActionSubmit)
}

// findLoginForm finds the password field, the user field of the same form (an email or text input) and the
// submit button of that form. It looks only at the elements of the page. The elements come in the order of the
// accessibility tree, which is not always the order of the document: microblog lists its "Sign In" button
// before the inputs, so the fields are matched by form, never by position.
func findLoginForm(elements []Element) (loginForm, bool) {
	pw := slices.IndexFunc(elements, func(e Element) bool {
		return e.Tag == "input" && strings.EqualFold(e.Type, "password")
	})
	if pw < 0 {
		return loginForm{}, false
	}
	form := loginForm{password: elements[pw]}
	user := userField(elements, pw)
	// The submit after the password wins, as in the document; any other submit of the form is the fallback.
	isSubmit := func(e Element) bool { return e.Form == form.password.Form && e.isSubmit() }
	submit := slices.IndexFunc(elements[pw+1:], isSubmit)
	if submit >= 0 {
		submit += pw + 1
	} else {
		submit = slices.IndexFunc(elements[:pw], isSubmit)
	}
	if user < 0 || submit < 0 {
		return loginForm{}, false
	}
	form.user, form.submit = elements[user], elements[submit]
	for _, e := range elements[:submit] {
		if e.Role == form.submit.Role && e.Name == form.submit.Name {
			form.submitOrdinal++
		}
	}
	return form, true
}

// userField returns the user input of the form of the password at pw: the nearest one before it, as in the
// document, unless another input of the form is named like a user; -1 when the form has none.
func userField(elements []Element, pw int) int {
	inForm := func(i int) bool {
		e := elements[i]
		return i != pw && e.Form == elements[pw].Form && e.Tag == "input" && isUserType(e.Type) && !isCaptcha(e)
	}
	user := -1
	for i := pw - 1; i >= 0 && user < 0; i-- {
		if inForm(i) {
			user = i
		}
	}
	for i := range elements {
		if inForm(i) && (user < 0 || looksLikeUser(elements[i]) && !looksLikeUser(elements[user])) {
			user = i
		}
	}
	return user
}

// looksLikeUser reports whether an input is likely the user name or email of a login form.
func looksLikeUser(e Element) bool {
	if strings.EqualFold(e.Type, "email") {
		return true
	}
	text := strings.ToLower(e.Name + " " + e.Selector)
	for _, w := range []string{"user", "email", "login", "correo", "usuario", "mail"} {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func isUserType(t string) bool {
	switch strings.ToLower(t) {
	case "", "text", "email", "tel":
		return true
	}
	return false
}

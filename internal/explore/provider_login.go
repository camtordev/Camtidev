package explore

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/model"
)

// ProviderRole is the role of who signs in with a login provider when config.yml declares no role.
const ProviderRole = "user"

// providerLogin is what the report says as the login of a role that signed in with a provider.
const providerLogin = "simulated login provider"

// providerWords name a control that signs in with a provider of the simulators, in its text or its address.
var providerWords = regexp.MustCompile(`(?i)google|github|microsoft|azure|\b(sso|oauth2?|oidc|openid)\b|office ?365`)

// loginAddress matches the addresses where a login starts or comes back.
var loginAddress = regexp.MustCompile(`(?i)auth|log-?in|sign-?in|connect|callback|sso|oidc`)

// startsLogin reports whether opening route signs in with the simulated provider. Only the login itself does it: a
// visitor who opened /auth/google would go on with a session, and everything would look public.
func (r *run) startsLogin(route string) bool {
	return r.in.ProviderLogin && providerWords.MatchString(route) && loginAddress.MatchString(route)
}

// providerControl returns the position of the first link or button of the system that signs in with a provider, or -1.
// A link to another host, such as the repository of the project on GitHub, is not one.
func (r *run) providerControl(elements []Element) int {
	for i, e := range elements {
		if e.Selector == "" || !providerWords.MatchString(e.Name+" "+e.Href) {
			continue
		}
		if e.Tag == "button" || e.isSubmit() {
			return i
		}
		if u, err := r.base.Parse(e.Href); e.isLink() && err == nil && u.Host == r.base.Host {
			return i
		}
	}
	return -1
}

// noteProvider remembers the first page that offers a visitor to sign in with a provider.
func (r *run) noteProvider(role string, it item, page Page) {
	if r.in.ProviderLogin && role == AnonymousRole && r.provider == "" && r.providerControl(page.Elements) >= 0 {
		r.provider = it.path
	}
}

// exploreWithProvider explores with ProviderRole a system without declared roles where a visitor can sign in with a
// provider: storybooks, with only "Log in with Google", showed nothing but its home page.
func (r *run) exploreWithProvider(ctx context.Context) error {
	if !r.in.ProviderLogin || len(r.roles) != 1 || r.roles[0].Name != AnonymousRole {
		return nil
	}
	if r.provider == "" && r.only != nil {
		if err := r.findProvider(ctx); err != nil {
			return err
		}
	}
	if r.provider == "" {
		return nil
	}
	role := Role{Name: ProviderRole}
	r.roles = append(r.roles, role)
	r.rec.noCredentials = map[string]bool{role.Name: true}
	r.rec.roles[role.Name], r.visited[role.Name] = model.RoleID(role.Name), map[string]bool{}
	return r.exploreRole(ctx, role)
}

// findProvider looks for the page to sign in from in a partial run, which does not explore the start page again.
func (r *run) findProvider(ctx context.Context) error {
	tab := r.tabs[AnonymousRole]
	page, err := r.open(ctx, tab, r.base.String()+"/")
	if err != nil {
		return fmt.Errorf("%w: visit start page: %w", ErrBrowser, err)
	}
	if r.providerControl(page.Elements) < 0 {
		if page, err = r.loginPage(ctx, tab, page); err != nil {
			return err
		}
	}
	r.noteProvider(AnonymousRole, item{path: pathOf(page.URL)}, page)
	return nil
}

// signsInAsTestUser reports whether role can be the test user of the simulated provider: the only role there is, or the
// one with its address. With several roles, everything seen would be attributed to a role that nobody signed in as.
func (r *run) signsInAsTestUser(role Role) bool {
	return role.Login == "" || strings.EqualFold(role.Login, sandbox.TestUserEmail) || len(r.roles) == 1
}

// backIn reports whether the browser returned from the provider with a session: to a page of the system that answers,
// other than the one it left, and that no longer offers to sign in.
func (r *run) backIn(from, landing Page) bool {
	return strings.HasPrefix(landing.URL, r.base.String()+"/") && landing.Status < 400 && !landing.hasPassword() &&
		(landing.Fingerprint != from.Fingerprint || pathOf(landing.URL) != pathOf(from.URL)) &&
		r.providerControl(landing.Elements) < 0
}

// reenterWithProvider signs role in again when its session ended, such as after the database went back to its template
// data. Without the control on the page the session is still open.
func (r *run) reenterWithProvider(ctx context.Context, tab Tab, from string) (bool, error) {
	page, err := r.open(ctx, tab, r.base.String()+from)
	if err != nil {
		return false, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	i := r.providerControl(page.Elements)
	if i < 0 {
		return true, nil
	}
	landing, err := tab.Click(ctx, page.Elements[i].Selector)
	if err != nil {
		return false, fmt.Errorf("%w: sign in with a provider: %w", ErrBrowser, err)
	}
	return r.backIn(page, landing), nil
}

// signInWithProvider clicks the control of page that signs in with a provider. The simulator logs its test user in and
// sends the browser back to the system; it returns the page where the session starts, or nil when there is none.
func (r *run) signInWithProvider(ctx context.Context, tab Tab, role Role, page Page, rec Login) (*item, error) {
	i := r.providerControl(page.Elements)
	if !r.in.ProviderLogin || i < 0 {
		rec.Error = errNoLoginForm.Error()
		r.report.Logins = append(r.report.Logins, rec)
		return nil, nil
	}
	if !r.signsInAsTestUser(role) {
		rec.Error = "the simulated provider only signs in " + sandbox.TestUserEmail
		r.report.Logins = append(r.report.Logins, rec)
		return nil, nil
	}
	path := pathOf(page.URL)
	route := r.data.pattern(path)
	if _, err := r.visit(ctx, tab, role.Name, item{path: path, route: route, page: &page}); err != nil {
		return nil, err
	}
	// The visit may leave a menu open, so the control is clicked on the page as it loads.
	if _, err := r.open(ctx, tab, r.base.String()+path); err != nil {
		return nil, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	landing, err := tab.Click(ctx, page.Elements[i].Selector)
	if err != nil {
		return nil, fmt.Errorf("%w: sign in with a provider: %w", ErrBrowser, err)
	}
	rec.Login, rec.URL = providerLogin, r.rec.relative(landing.URL)
	if rec.OK = r.backIn(page, landing); !rec.OK {
		rec.Error = fmt.Sprintf("login with the provider rejected: %s at %s", statusText(landing.Status), rec.URL)
		r.report.Logins = append(r.report.Logins, rec)
		return nil, nil
	}
	r.report.Logins = append(r.report.Logins, rec)
	r.providerAt[role.Name] = path
	act := r.controlAction(role.Name, route, page.Elements, i)
	to := r.data.pattern(pathOf(landing.URL))
	// With a session the same addresses can be other pages.
	delete(r.visited[role.Name], route)
	delete(r.visited[role.Name], to)
	r.rec.edges = append(r.rec.edges, edge{role: role.Name, from: r.rec.firstState[[2]string{role.Name, route}],
		action: act, route: to})
	return &item{path: pathOf(landing.URL), route: to, via: act, page: &landing}, nil
}

// controlAction returns the ID of the action of element i, as the recorder gave it to the first state of route.
func (r *run) controlAction(role, route string, elements []Element, i int) string {
	ordinal := 0
	for _, e := range elements[:i] {
		if e.Role == elements[i].Role && e.Name == elements[i].Name {
			ordinal++
		}
	}
	state := r.rec.firstState[[2]string{role, route}]
	return r.rec.action(model.ElementID(state, elements[i].Role, elements[i].Name, ordinal), elements[i])
}

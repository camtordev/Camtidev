package explore

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// ProviderRole is the role of who signs in with a login provider when config.yml declares no role.
const ProviderRole = "user"

// providerLogin is what the report says as the login of a role that signed in with a provider.
const providerLogin = "simulated login provider"

// providerWords name a control that signs in with a provider of the simulators, in its text or its address.
var providerWords = regexp.MustCompile(`(?i)google|github|microsoft|azure|\b(sso|oauth2?|oidc|openid)\b|office ?365`)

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
	if r.provider == "" || len(r.roles) != 1 {
		return nil
	}
	role := Role{Name: ProviderRole}
	r.roles = append(r.roles, role)
	r.rec.noCredentials = map[string]bool{role.Name: true}
	r.rec.roles[role.Name], r.visited[role.Name] = model.RoleID(role.Name), map[string]bool{}
	return r.exploreRole(ctx, role)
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
	back := strings.HasPrefix(landing.URL, r.base.String()+"/") && landing.Status < 400 && !landing.hasPassword()
	if rec.OK = back && landing.Fingerprint != page.Fingerprint; !rec.OK {
		rec.Error = fmt.Sprintf("login with the provider rejected: %s at %s", statusText(landing.Status), rec.URL)
		r.report.Logins = append(r.report.Logins, rec)
		return nil, nil
	}
	r.report.Logins = append(r.report.Logins, rec)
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

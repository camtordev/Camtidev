package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// providerSite is a system like storybooks: its only way in is "Log in with Google", and its footer links to the
// repository of the project on GitHub.
func providerSite(back string) *exploretest.Site {
	google := exploretest.Link("Log in with Google", "/auth/google")
	repo := exploretest.Link("GitHub", "https://github.com/acme/stories")
	click := exploretest.Click{Path: back}
	if back == "/dashboard" {
		click.SignIn = explore.ProviderRole
	}
	home := explore.Page{Title: "Inicio", Fingerprint: "fp:inicio", Elements: []explore.Element{repo, google}}
	return &exploretest.Site{Base: "http://demo.test", LoginPath: "/inicio", Landing: "/dashboard", Home: "/inicio",
		Pages: map[string]exploretest.SitePage{
			"/inicio": {Public: true, Clicks: map[string]exploretest.Click{google.Selector: click},
				Page: home},
			"/dashboard": {Page: explore.Page{Title: "Dashboard", Fingerprint: "fp:dash",
				Elements: []explore.Element{exploretest.Link("Nueva", "/stories/add")}}},
			"/stories/add": {Page: explore.Page{Title: "Nueva historia", Fingerprint: "fp:add"}},
		}}
}

func providerInput(simulated bool) explore.Input {
	return explore.Input{AnalysisKey: "demo", BaseURL: "http://demo.test", Routes: []string{"/stories/add"},
		ProviderLogin: simulated}
}

// CA-SIM-02.3, CA-EXP-01.1: a system without declared roles whose only login is a provider is explored as a visitor
// and as the test user of the provider, with the click as the transition into the system.
func TestEXP01_1_SignInWithASimulatedProvider(t *testing.T) {
	res := explored(t, providerSite("/dashboard"), providerInput(true))

	require.Len(t, res.Report.Logins, 2)
	login := res.Report.Logins[1]
	assert.True(t, login.OK, login.Error)
	assert.Equal(t, explore.ProviderRole, login.Role)
	assert.Equal(t, "/dashboard", login.URL)
	add := route(t, res.Report, "/stories/add")
	assert.Equal(t, explore.AccessAllowed, add.Access[explore.ProviderRole])
	assert.Equal(t, explore.AccessDenied, add.Access[explore.AnonymousRole])
	roles := map[string]string{}
	for _, r := range res.Model.Entities.Roles {
		roles[r.Name] = r.CredentialsRef
	}
	assert.Equal(t, map[string]string{explore.AnonymousRole: "", explore.ProviderRole: ""}, roles)
	into := 0
	for _, tr := range res.Model.Entities.Transitions {
		if tr.Role == model.RoleID(explore.ProviderRole) {
			into++
		}
	}
	assert.Equal(t, 2, into, "the login and the link to the form")
}

// A provider that sends the visitor back to the same page did not log anyone in, and without a simulator the provider
// is not even tried.
func TestEXP01_1_ProviderThatRejects(t *testing.T) {
	rejected := explored(t, providerSite("/inicio"), providerInput(true))
	require.Len(t, rejected.Report.Logins, 2)
	assert.False(t, rejected.Report.Logins[1].OK)
	assert.Contains(t, rejected.Report.Logins[1].Error, "provider rejected")

	site := providerSite("/dashboard")
	alone := explored(t, site, providerInput(false))
	assert.Len(t, alone.Report.Logins, 1)
	assert.Empty(t, site.Clicks())
}

// CA-EXP-01.1: a role of config.yml whose login page has no password signs in with the provider too.
func TestEXP01_1_DeclaredRoleSignsInWithTheProvider(t *testing.T) {
	in := providerInput(true)
	in.Roles = []explore.Role{{Name: explore.ProviderRole, Login: "ana@example.test"}}

	res := explored(t, providerSite("/dashboard"), in)

	require.Len(t, res.Report.Logins, 1)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
}

// A partial run does not explore the start page again, but it still finds there how to sign in: otherwise the affected
// screens lost their role and their states.
func TestREG02_PartialRunSignsInWithTheProvider(t *testing.T) {
	in := providerInput(true)
	in.Only = []string{"/stories/add", "/dashboard"}

	res := explored(t, providerSite("/dashboard"), in)

	add := route(t, res.Report, "/stories/add")
	assert.Equal(t, explore.AccessAllowed, add.Access[explore.ProviderRole])
}

// CA-EXP-01.1: a login page with a form and a provider: without a user in config.yml the provider is the way in,
// and the form is not sent empty.
func TestEXP01_1_ProviderBesideAForm(t *testing.T) {
	site := providerSite("/dashboard")
	home := site.Pages["/inicio"]
	form := exploretest.DemoSite()
	home.Page.Elements = append(home.Page.Elements, form.Pages[form.LoginPath].Page.Elements...)
	site.Pages["/inicio"] = home

	res := explored(t, site, providerInput(true))

	require.Len(t, res.Report.Logins, 2)
	assert.True(t, res.Report.Logins[1].OK, res.Report.Logins[1].Error)
	for _, s := range site.Submissions() {
		for _, f := range s.Fills {
			assert.NotEmpty(t, f.Value, "the form is never sent empty")
		}
	}
}

// The provider signs in one user, so it cannot stand for each of several roles: what an editor sees would be recorded
// as what the administrator sees.
func TestEXP01_1_ProviderDoesNotStandForSeveralRoles(t *testing.T) {
	in := providerInput(true)
	in.Roles = []explore.Role{{Name: "admin", Login: "ana@example.test"}, {Name: "editor", Login: "luis@example.test"}}

	res := explored(t, providerSite("/dashboard"), in)

	require.Len(t, res.Report.Logins, 2)
	for _, l := range res.Report.Logins {
		assert.False(t, l.OK)
		assert.Contains(t, l.Error, "only signs in")
	}
}

// The visitor never opens the address that starts the login, which the code declares and the home page links to: with
// the simulated provider it would open a session, and the protected pages would look public (storybooks).
func TestEXP01_1_VisitorDoesNotStartTheLogin(t *testing.T) {
	site := providerSite("/dashboard")
	in := providerInput(true)
	in.Routes = append(in.Routes, "/auth/google", "/auth/google/callback")

	res := explored(t, site, in)

	assert.Zero(t, site.Visits("/auth/google"))
	assert.Zero(t, site.Visits("/auth/google/callback"))
	assert.Equal(t, explore.AccessDenied, route(t, res.Report, "/stories/add").Access[explore.AnonymousRole])
}

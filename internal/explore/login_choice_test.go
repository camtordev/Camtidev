package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// input returns an input of a form with a selector of its own, for the pages with two forms.
func input(label, name, typ, form string) explore.Element {
	e := exploretest.Input(label, name, typ, form, true)
	e.Selector = form + " #" + name
	return e
}

// CA-EXP-01.1: on a page with the two forms, the one that says "Sign Up" is not the login, although it only asks for a
// name more.
func TestEXP01_1_SignUpWithTwoTextsBesideTheLogin(t *testing.T) {
	site := exploretest.DemoSite()
	login := site.Pages[site.LoginPath].Page
	login.Elements = append([]explore.Element{input("Name", "name", "text", "form.new"),
		input("Email", "email", "email", "form.new"), input("Password", "password", "password", "form.new"),
		exploretest.Button("Sign Up", "form.new")}, login.Elements...)
	site.Pages[site.LoginPath] = exploretest.SitePage{Public: true, Page: login}

	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	require.Len(t, res.Report.Logins, 1)
	require.Len(t, site.Submissions(), 1)
	assert.Equal(t, "form.login button[type=submit]", site.Submissions()[0].Submit)
}

// CA-EXP-01.1: the login page that the dev declares is the login, also when it asks for more than usual and another
// page of the system has a smaller form.
func TestEXP01_1_DeclaredLoginThatAsksForMore(t *testing.T) {
	site := hiddenLoginSite("/acceso")
	login := site.Pages["/acceso"].Page
	login.Elements = append([]explore.Element{input("Empresa", "company", "text", "form.login"),
		input("Sede", "branch", "text", "form.login")}, login.Elements...)
	site.Pages["/acceso"] = exploretest.SitePage{Public: true, Page: login}
	site.Pages["/login"] = exploretest.SitePage{Public: true, Page: explore.Page{Fingerprint: "fp:other",
		Elements: []explore.Element{input("User", "user", "text", "form.other"),
			input("Password", "password", "password", "form.other"), exploretest.Button("Enter", "form.other")}}}
	in := adminInput()
	in.LoginPath = "/acceso"

	_, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), in)

	require.NoError(t, err)
	assert.Zero(t, site.Visits("/login"))
}

// CA-EXP-01.1: a start page with a login that asks for more than usual and a provider is filled on that page, not on
// the last one that was tried.
func TestEXP01_1_LongLoginBesideAProvider(t *testing.T) {
	site := hiddenLoginSite("/inicio")
	page := exploretest.DemoSite().Pages["/login"].Page
	page.Elements = append([]explore.Element{input("Empresa", "company", "text", "form.login"),
		input("Sede", "branch", "text", "form.login")}, page.Elements...)
	page.Elements = append(page.Elements, exploretest.Link("Log in with Google", "/auth/google"))
	site.Pages["/inicio"] = exploretest.SitePage{Public: true, Page: page}
	in := adminInput()
	in.ProviderLogin = true

	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), in)

	require.NoError(t, err)
	require.Len(t, res.Report.Logins, 1)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
	assert.Equal(t, 1, site.Visits("/inicio"), "back to the page of the form")
	assert.Zero(t, site.Visits("/auth/google"), "opening it would sign the test user in")
}

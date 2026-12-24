package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// openSite creates a user with each submission of its sign-up, as an application without seeders does.
type openSite struct{ *exploretest.Site }

func (s openSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return openTab{Tab: tab, site: s.Site}, err
}

type openTab struct {
	explore.Tab
	site *exploretest.Site
}

func (t openTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	if submit == "form.signup button[type=submit]" {
		sent := map[string]string{}
		for _, f := range fills {
			sent[f.Selector] = f.Value
		}
		if sent["#f-password"] == sent["#f-confirm"] {
			t.site.Users[sent["#f-email"]] = exploretest.User{Password: sent["#f-password"], Role: "admin"}
		}
	}
	return t.Tab.Submit(ctx, fills, submit)
}

func signUpSite() openSite {
	site := exploretest.DemoSite()
	site.Users = map[string]exploretest.User{}
	login := site.Pages[site.LoginPath]
	login.Page.Elements = append(login.Page.Elements, exploretest.Link("Create an account", "/join"))
	site.Pages[site.LoginPath] = login
	site.Pages["/join"] = exploretest.SitePage{Public: true, Page: explore.Page{Fingerprint: "fp:join",
		Elements: []explore.Element{exploretest.Input("Name", "name", "text", "form.signup", true),
			exploretest.Input("Mail", "email", "text", "form.signup", true),
			exploretest.Input("Password", "password", "password", "form.signup", true),
			exploretest.Input("Again", "confirm", "password", "form.signup", true),
			exploretest.Button("Join", "form.signup")}}}
	return openSite{site}
}

// CA-DAT-04.3, CA-EXP-01.1: the only user of the dev that the application does not know is created with its sign-up
// (placement-cell).
func TestEXP01_1_UserCreatedWithTheSignUp(t *testing.T) {
	in := adminInput()
	in.SignUp = true

	res, err := explore.New(explore.Deps{Browser: signUpSite()}).Explore(context.Background(), in)

	require.NoError(t, err)
	require.Len(t, res.Report.Logins, 1)
	assert.True(t, res.Report.Logins[0].OK)
	assert.True(t, res.Report.Logins[0].SignedUp)
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/clientes").Access["admin"])
}

// Several users are not created so: the sign-up would give all of them the same permissions.
func TestEXP01_1_SeveralRolesAreNotSignedUp(t *testing.T) {
	in := adminInput()
	in.SignUp, in.Roles = true, exploretest.DemoRoles()

	res, err := explore.New(explore.Deps{Browser: signUpSite()}).Explore(context.Background(), in)

	require.NoError(t, err)
	for _, l := range res.Report.Logins {
		assert.False(t, l.OK)
		assert.False(t, l.SignedUp)
	}
}

package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// D-25: a login is good when the user also opens the pages called as its role; one whose administrator is refused in
// all of them is not (AmmaPickles-Ecommerce). Nothing else is explored.
func TestDAT04_1_LoginWithThePermissionsOfItsRole(t *testing.T) {
	for allowed, ok := range map[string]bool{"admin": true, "nobody": false} {
		site := exploretest.DemoSite()
		site.Pages["/admin/pedidos"] = exploretest.SitePage{Roles: []string{allowed},
			Page: explore.Page{Title: "Pedidos", Fingerprint: "fp:pedidos"}}
		in := adminInput()
		in.Routes = append(in.Routes, "/admin/pedidos")

		logins, err := explore.New(explore.Deps{Browser: site}).SignIn(context.Background(), in)

		require.NoError(t, err)
		require.Len(t, logins, 1)
		assert.Equal(t, ok, logins[0].OK, logins[0].Error)
		if !ok {
			assert.Contains(t, logins[0].Error, "/admin/pedidos")
		}
		assert.Zero(t, site.Visits("/clientes"))
	}
}

// D-25: the name of an address does not judge the other roles: /doctor/add adds a doctor, and only the administrator
// does it (DigiTechHealth).
func TestDAT04_1_PagesOfOtherRolesAreNotJudged(t *testing.T) {
	site := exploretest.DemoSite()
	site.Users["doc"] = exploretest.User{Password: "p", Role: "doctor"}
	site.Users["sub"] = exploretest.User{Password: "p", Role: "sub_admin"}
	site.Pages["/admin/users"] = exploretest.SitePage{Roles: []string{"admin"}, Page: explore.Page{Fingerprint: "fp:u"}}
	site.Pages["/doctor/add"] = exploretest.SitePage{Roles: []string{"admin"},
		Page: explore.Page{Title: "Add", Fingerprint: "fp:add"}}
	in := adminInput()
	in.Roles = []explore.Role{{Name: "doctor", Login: "doc", Password: "p"},
		{Name: "sub_admin", Login: "sub", Password: "p"}}
	in.Routes = append(in.Routes, "/doctor/add", "/admin/users")

	logins, err := explore.New(explore.Deps{Browser: site}).SignIn(context.Background(), in)

	require.NoError(t, err)
	assert.True(t, logins[0].OK, logins[0].Error)
	assert.True(t, logins[1].OK, logins[1].Error)
}

// D-25: the check, which explores nothing, tries the other logins too, and the one that is said to be of the user goes
// first (ECommerceShopingWebsite, whose customer was only tried in the login of the panel).
func TestDAT04_1_CheckTriesTheOtherLogins(t *testing.T) {
	for _, page := range []string{"", "/staff/login"} {
		site := exploretest.DemoSite()
		staff := site.Pages[site.LoginPath]
		staff.Page.Fingerprint, staff.Public = "fp:staff", true
		site.Pages["/staff/login"] = staff
		in := adminInput()
		in.Roles[0].Page = page
		if page == "" {
			in.Routes = append(in.Routes, "/staff/login")
		}

		logins, err := explore.New(explore.Deps{Browser: twoDoors{site}}).SignIn(context.Background(), in)

		require.NoError(t, err)
		assert.True(t, logins[0].OK, logins[0].Error)
		assert.Equal(t, "/staff/login", logins[0].Page)
	}
}

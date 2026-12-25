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

// CA-DAT-04.1: the page of a role is called as it, and the list of its people is not one.
func TestDAT04_1_PagesOfARole(t *testing.T) {
	for _, c := range []struct {
		role, address string
		own           bool
	}{{"doctor", "/doctor-dash/{id}", true}, {"customer", "/customer/orders", true}, {"customer", "/customers", false},
		{"user", "/users", false}, {"superadmin", "/admin/orders", true}, {"staff", "/admin", false}} {
		assert.Equal(t, c.own, explore.OwnPage(c.role, c.address), "%s %s", c.role, c.address)
	}
}

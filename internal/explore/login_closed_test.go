package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// CA-EXP-01.1: a shop keeps its login in a closed menu of the bar, and no page of its own has it. The menus of the
// start page are opened until one shows it (simple-e-commerce-website-with-php-mysqli).
func TestEXP01_1_LoginInAClosedMenu(t *testing.T) {
	site := exploretest.DemoSite()
	form := site.Pages["/login"].Page
	opener := func(name, selector string) explore.Element {
		return explore.Element{Role: "button", Name: name, Tag: "a", Popup: "menu", Selector: selector}
	}
	site.Pages["/tienda"] = exploretest.SitePage{Public: true,
		Page: explore.Page{Title: "Tienda", Fingerprint: "fp:tienda",
			Elements: []explore.Element{opener("Carrito", "#cart"), opener("Entrar", "#signin")}},
		Clicks: map[string]exploretest.Click{"#signin": {Page: form}}}
	site.Home, site.LoginPath = "/tienda", "/tienda"
	delete(site.Pages, "/login")
	in := adminInput()
	in.LoginPath = ""

	res := explored(t, site, in)

	require.NotEmpty(t, res.Report.Logins)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
	assert.NotZero(t, site.Visits("/clientes"))
}

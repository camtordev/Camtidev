package explore_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// iconSite is DemoSite with an icon that deletes in each row of its customers, by a link without a name of its own.
func iconSite(rows ...string) *exploretest.Site {
	site := exploretest.DemoSite()
	list := site.Pages["/clientes"]
	list.Page.Elements = slices.Clone(list.Page.Elements)
	list.Clicks = map[string]exploretest.Click{}
	for _, href := range rows {
		icon := exploretest.Link("", href)
		list.Page.Elements = append(list.Page.Elements, icon)
		list.Clicks[icon.Selector] = exploretest.Click{Path: "/clientes", Do: deleteLucia}
	}
	site.Pages["/clientes"] = list
	return site
}

// CA-EXP-04.1: a link whose address deletes is destructive, whatever its name: nobody follows it, one of each kind runs
// between two resets, and all of them are in the model.
func TestEXP04_1_LinkWhoseAddressDeletes(t *testing.T) {
	site := iconSite("/clientes/1/delete", "/clientes/2/delete", "/index.php?action=remove&id=1", "/clientes/deleted")

	res, _ := exploredReset(t, site)

	assert.Zero(t, site.Visits("/clientes/1/delete"))
	assert.Zero(t, site.Visits("/clientes/2/delete"))
	assert.Zero(t, site.Visits("/index.php"))
	assert.Equal(t, 1, site.Visits("/clientes/deleted"), "a list of deleted records is a page")
	var triggers []string
	for _, d := range res.Report.Destructive {
		if d.Name == "" {
			assert.True(t, d.Executed, d.Reason)
			triggers = append(triggers, d.Trigger)
		}
	}
	assert.Equal(t, []string{explore.TriggerAddress, explore.TriggerAddress}, triggers)
	destructive := 0
	for _, a := range res.Model.Entities.Actions {
		if a.Destructive && a.Kind == "navigate" {
			destructive++
		}
	}
	assert.Equal(t, 3, destructive)
}

// CA-EXP-04.1: without a reset the link is only reported.
func TestEXP04_1_LinkThatDeletesWithoutAReset(t *testing.T) {
	site := iconSite("/clientes/1/delete")

	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	d, ok := destructiveOf(res.Report, "")
	require.True(t, ok)
	assert.False(t, d.Executed)
	assert.Zero(t, site.Visits("/clientes/1/delete"))
}

// CA-EXP-04.1: the page of a framework that asks before it deletes, as the one of Django at the same address, is still
// a screen: it is reached by the action.
func TestEXP04_1_PageThatAsksBeforeItDeletes(t *testing.T) {
	site := iconSite("/clientes/1/delete")
	list := site.Pages["/clientes"]
	for selector := range list.Clicks {
		list.Clicks[selector] = exploretest.Click{Path: "/clientes/1/delete"}
	}
	site.Pages["/clientes/1/delete"] = exploretest.SitePage{Page: explore.Page{Title: "¿Seguro?",
		Fingerprint: "fp:sure"}}

	res, _ := exploredReset(t, site)

	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/clientes/{id}/delete").Access["admin"])
}

// CA-EXP-04.1: a link that deletes in another language, by its address or because it asks whether one is sure, is not
// followed: following it took the users of cbt-flask away before they signed in.
func TestEXP04_1_LinkThatDeletesInAnotherLanguage(t *testing.T) {
	site := iconSite("/clientes/hapus/1", "/clientes/xoa/2")
	list := site.Pages["/clientes"]
	list.Page.Elements[len(list.Page.Elements)-1].Confirms = true
	site.Pages["/clientes"] = list

	_, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.Zero(t, site.Visits("/clientes/hapus/1"))
	assert.Zero(t, site.Visits("/clientes/xoa/2"))
}

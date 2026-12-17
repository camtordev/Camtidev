package explore_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// Selectors of the elements that open states on the panel of statesSite.
const (
	helpButton  = "button[data-open]"
	tabNotes    = "#tab-notes"
	tabHistory  = "#tab-history"
	menuButton  = "#menu"
	toReport    = "#go-report"
	deleteAllID = "#delete-all"
)

func button(name, selector, popup string) explore.Element {
	return explore.Element{Role: "button", Name: name, Tag: "button", Type: "button", Selector: selector,
		Popup: popup}
}

func tabEl(name, selector string) explore.Element {
	return explore.Element{Role: "tab", Name: name, Tag: "button", Type: "button", Selector: selector}
}

// statesSite is DemoSite with a panel whose help button opens a dialog, two tabs with the same
// controls, a menu with a link, a button that navigates and a destructive button.
func statesSite() *exploretest.Site {
	site := exploretest.DemoSite()
	sp := site.Pages["/panel"]
	sp.Page.Elements = []explore.Element{exploretest.Link("Clientes", "/clientes"),
		button("Ayuda", helpButton, "dialog"), tabEl("Notas", tabNotes), tabEl("Historial", tabHistory),
		button("Opciones", menuButton, "menu"), button("Ver reporte", toReport, ""),
		button("Eliminar todo", deleteAllID, "")}
	dialog := sp.Page
	dialog.Fingerprint, dialog.Coarse, dialog.Dialog = "fp:panel+dialog", "c:dialog", true
	dialog.Elements = append(dialog.Elements, button("Cerrar", "#close", ""))
	notes := sp.Page
	notes.Fingerprint, notes.Coarse = "fp:panel+notes", "c:tabpanel"
	history := sp.Page
	history.Fingerprint, history.Coarse = "fp:panel+history", "c:tabpanel"
	menu := sp.Page
	menu.Fingerprint, menu.Coarse = "fp:panel+menu", "c:menu"
	menu.Elements = append(menu.Elements, exploretest.Link("Mapa", "/mapa"))
	sp.Page.Coarse = "c:panel"
	sp.Clicks = map[string]exploretest.Click{helpButton: {Page: dialog}, tabNotes: {Page: notes},
		tabHistory: {Page: history}, menuButton: {Page: menu}, toReport: {Path: "/reporte"},
		deleteAllID: {Path: exploretest.InjectedRoute}}
	site.Pages["/panel"] = sp
	return site
}

func statesOf(res *explore.Result, kind model.StateKind) []model.State {
	var out []model.State
	for _, s := range res.Model.Entities.States {
		if s.Kind == kind {
			out = append(out, s)
		}
	}
	return out
}

func adminInput() explore.Input {
	in := demoInput()
	in.Roles = []explore.Role{{Name: "admin", Login: exploretest.AdminLogin, Password: exploretest.AdminPassword}}
	return in
}

// TestEXP02_ClickOpensStatesOfThePage: a dialog, two tabs and a menu are states of the panel with
// their kind, each with a transition from the panel through the click.
func TestEXP02_ClickOpensStatesOfThePage(t *testing.T) {
	res := explored(t, statesSite(), adminInput())
	assert.Len(t, statesOf(res, model.StateModal), 1)
	assert.Len(t, statesOf(res, model.StateTab), 2)
	assert.Len(t, statesOf(res, model.StateMenu), 1)
	panel := model.ScreenID("/panel", "GET")
	for _, s := range append(statesOf(res, model.StateModal), statesOf(res, model.StateMenu)...) {
		assert.Equal(t, panel, s.Screen)
		var from bool
		for _, tr := range res.Model.Entities.Transitions {
			if tr.To == s.ID {
				from = true
				assert.Equal(t, model.RoleID("admin"), tr.Role)
			}
		}
		assert.True(t, from, "transition into %s", s.ID)
	}
}

// TestEXP02_ClickStateElementsAndLinks: the elements of a state opened by a click are recorded and
// its links are followed.
func TestEXP02_ClickStateElementsAndLinks(t *testing.T) {
	site := statesSite()
	site.Pages["/panel"].Page.Elements[0] = exploretest.Link("Panel", "/panel") // only the menu links /mapa
	res := explored(t, site, adminInput())
	modal := statesOf(res, model.StateModal)
	require.Len(t, modal, 1)
	var closeBtn bool
	for _, e := range res.Model.Entities.Elements {
		closeBtn = closeBtn || (e.State == modal[0].ID && e.AccessibleName == "Cerrar")
	}
	assert.True(t, closeBtn, "element of the dialog recorded")
	assert.Positive(t, site.Visits("/mapa"), "link of the menu followed")
}

// TestEXP02_ClickToOtherRouteIsFollowed: a button that navigates leads to its route like a link.
func TestEXP02_ClickToOtherRouteIsFollowed(t *testing.T) {
	res := explored(t, statesSite(), adminInput())
	rr := route(t, res.Report, "/reporte")
	assert.True(t, rr.Linked)
}

// TestEXP02_DestructiveNotClicked: a destructive button is never clicked by the state search.
func TestEXP02_DestructiveNotClicked(t *testing.T) {
	site := statesSite()
	explored(t, site, adminInput())
	for _, c := range site.Clicks() {
		assert.NotContains(t, c, deleteAllID)
	}
	assert.Zero(t, site.Visits(exploretest.InjectedRoute))
}

// TestEXP02_3_GranularityChangesStateCount (T-EXP-02.3): the same site explored with the fine and the
// coarse granularity gives different, documented state counts: fine keeps one state per tab, coarse
// merges the two tabs, which have the same kind of controls.
func TestEXP02_3_GranularityChangesStateCount(t *testing.T) {
	fine := explored(t, statesSite(), adminInput())
	in := adminInput()
	in.Granularity = explore.GranularityCoarse
	coarse := explored(t, statesSite(), in)
	assert.Len(t, statesOf(fine, model.StateTab), 2)
	assert.Len(t, statesOf(coarse, model.StateTab), 1)
	assert.Len(t, statesOf(coarse, model.StateModal), 1)
	assert.Equal(t, len(fine.Model.Entities.States)-1, len(coarse.Model.Entities.States))
}

// TestEXP02_FrontierWhenLimitReached: a state limit cuts the clicks and the ones left are written to
// the frontier.
func TestEXP02_FrontierWhenLimitReached(t *testing.T) {
	in := adminInput()
	in.Limits.MaxStates = 3 // login, panel and one more
	res, err := explore.New(explore.Deps{Browser: statesSite()}).Explore(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, explore.StopMaxStates, res.Report.Stopped)
	require.NotEmpty(t, res.Report.Frontier)
	for _, f := range res.Report.Frontier {
		assert.Equal(t, "admin", f.Role)
		assert.Equal(t, "/panel", f.Route)
		assert.NotEmpty(t, f.Selector)
	}
}

// TestEXP02_LoginFormNotExpanded: no click happens on the login form.
func TestEXP02_LoginFormNotExpanded(t *testing.T) {
	site := statesSite()
	explored(t, site, adminInput())
	for _, c := range site.Clicks() {
		assert.NotContains(t, c, "/login ")
	}
}

// TestEXP02_FrontierFileWritten: Write saves frontier.json, an empty list when nothing was left.
func TestEXP02_FrontierFileWritten(t *testing.T) {
	in := adminInput()
	in.Limits.MaxStates = 3
	res, err := explore.New(explore.Deps{Browser: statesSite()}).Explore(context.Background(), in)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, explore.Write(context.Background(), dir, res))
	var got []explore.Frontier
	readJSON(t, filepath.Join(dir, explore.FrontierFile), &got)
	assert.Equal(t, res.Report.Frontier, got)

	empty := t.TempDir()
	require.NoError(t, explore.Write(context.Background(), empty, explored(t, exploretest.DemoSite(), demoInput())))
	data, err := os.ReadFile(filepath.Join(empty, explore.FrontierFile))
	require.NoError(t, err)
	assert.JSONEq(t, "[]", string(data))
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, v))
}

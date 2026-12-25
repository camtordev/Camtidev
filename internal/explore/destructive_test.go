package explore_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

const (
	deleteSel  = "form.delete button[type=submit]"
	archiveSel = "#archive"
	discardSel = "#discard"
	closeSel   = "#close-account"
	yesSel     = "#yes"
)

// deleteSite is DemoSite where the Eliminar button of a customer deletes Lucía García from the list
// and goes back to the list, as F-LAR does.
func deleteSite() *exploretest.Site {
	site := exploretest.DemoSite()
	detail := site.Pages["/clientes/1"]
	post := explore.Request{Method: "POST", URL: site.Base + "/clientes/1", Type: "Document", Status: 302}
	detail.Clicks = map[string]exploretest.Click{deleteSel: {Path: "/clientes",
		Page: explore.Page{Requests: []explore.Request{post}}, Do: deleteLucia}}
	site.Pages["/clientes/1"] = detail
	return site
}

func deleteLucia(s *exploretest.Site) {
	list := s.Pages["/clientes"]
	list.Page.Elements = slices.DeleteFunc(slices.Clone(list.Page.Elements),
		func(e explore.Element) bool { return e.Name == "Lucía García" })
	list.Page.Text = append(slices.Clone(list.Page.Text), "Cliente eliminado")
	s.SetPage("/clientes", list)
}

func exploredReset(t *testing.T, site *exploretest.Site) (*explore.Result, *exploretest.Resetter) {
	t.Helper()
	res := exploretest.NewResetter(site)
	out, err := explore.New(explore.Deps{Browser: site, Resetter: res}).Explore(context.Background(), adminInput())
	require.NoError(t, err)
	return out, res
}

// around returns the events just before and just after the first event that starts with prefix.
func around(t *testing.T, events []string, prefix string) (string, string) {
	t.Helper()
	i := slices.IndexFunc(events, func(e string) bool { return strings.HasPrefix(e, prefix) })
	require.GreaterOrEqual(t, i, 1, "%q not in %v", prefix, events)
	require.Less(t, i, len(events)-1)
	return events[i-1], events[i+1]
}

func destructiveOf(rep explore.Report, name string) (explore.DestructiveRecord, bool) {
	i := slices.IndexFunc(rep.Destructive, func(d explore.DestructiveRecord) bool { return d.Name == name })
	if i < 0 {
		return explore.DestructiveRecord{}, false
	}
	return rep.Destructive[i], true
}

// TestEXP04_1_ResetBeforeAndAfterDelete (T-EXP-04.1, U part): deleting a customer runs right after a
// reset of the database and is followed by another, both in the report; the list shows the template
// data again afterwards, and the delete has its transition to the list.
func TestEXP04_1_ResetBeforeAndAfterDelete(t *testing.T) {
	site := deleteSite()
	res, _ := exploredReset(t, site)
	before, after := around(t, site.Events(), "confirm /clientes/1 "+deleteSel)
	assert.Equal(t, "reset", before)
	assert.Equal(t, "reset", after)
	d, ok := destructiveOf(res.Report, "Eliminar")
	require.True(t, ok)
	assert.True(t, d.Executed)
	assert.Equal(t, explore.TriggerName, d.Trigger)
	require.Len(t, res.Report.Resets, 2)
	assert.Equal(t, explore.ResetBefore, res.Report.Resets[0].When)
	assert.Equal(t, explore.ResetAfter, res.Report.Resets[1].When)
	assert.Equal(t, d.Action, res.Report.Resets[0].Action)

	tab, err := site.Open(context.Background())
	require.NoError(t, err)
	list, err := tab.Visit(context.Background(), site.Base+"/clientes")
	require.NoError(t, err)
	assert.NotContains(t, list.Text, "Cliente eliminado", "the list shows the template data again")

	var reached bool
	for _, tr := range res.Model.Entities.Transitions {
		reached = reached || (tr.Action == d.Action && tr.From == d.State && tr.From != tr.To)
	}
	assert.True(t, reached, "the delete has a transition to the list")
	assert.True(t, actionOf(t, res, d.Action).Destructive)
}

// TestEXP04_1_ConfirmDialogIsDestructive (CA-EXP-04.1): a button whose click asks with confirm() is
// destructive even without a destructive name: the state search dismisses the dialog, and the
// destructive phase accepts it between two resets.
func TestEXP04_1_ConfirmDialogIsDestructive(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages["/panel"]
	panel.Page.Elements = append(slices.Clone(panel.Page.Elements), button("Archivar", archiveSel, ""))
	ran := 0
	panel.Clicks = map[string]exploretest.Click{archiveSel: {Dialog: true, Do: func(*exploretest.Site) { ran++ }}}
	site.Pages["/panel"] = panel
	res, _ := exploredReset(t, site)
	d, ok := destructiveOf(res.Report, "Archivar")
	require.True(t, ok)
	assert.Equal(t, explore.TriggerDialog, d.Trigger)
	assert.True(t, d.Executed)
	assert.Equal(t, 1, ran, "only the accepted dialog runs the action")
	before, after := around(t, site.Events(), "confirm /panel "+archiveSel)
	assert.Equal(t, "reset", before)
	assert.Equal(t, "reset", after)
	assert.True(t, actionOf(t, res, d.Action).Destructive)
}

// TestEXP04_1_DeleteRequestIsDestructive (CA-EXP-04.1): a click that sends DELETE is marked
// destructive; it already ran, so the database is reset right after it and the report says so.
func TestEXP04_1_DeleteRequestIsDestructive(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages["/panel"]
	panel.Page.Elements = append(slices.Clone(panel.Page.Elements), button("Descartar borrador", discardSel, ""))
	del := explore.Request{Method: "DELETE", URL: site.Base + "/borradores/1", Type: "Fetch", Status: 204}
	page := panel.Page
	page.Requests = []explore.Request{del}
	panel.Clicks = map[string]exploretest.Click{discardSel: {Page: page}}
	site.Pages["/panel"] = panel
	res, _ := exploredReset(t, site)
	d, ok := destructiveOf(res.Report, "Descartar borrador")
	require.True(t, ok)
	assert.Equal(t, explore.TriggerDelete, d.Trigger)
	assert.True(t, d.Executed)
	assert.NotEmpty(t, d.Reason)
	_, after := around(t, site.Events(), "click /panel "+discardSel)
	assert.Equal(t, "reset", after)
	assert.True(t, actionOf(t, res, d.Action).Destructive)
}

// TestEXP04_1_PageDialogConfirmed: a destructive button that opens a confirmation dialog of the page
// gets its confirm button pressed in the same phase.
func TestEXP04_1_PageDialogConfirmed(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages["/panel"]
	panel.Page.Elements = append(slices.Clone(panel.Page.Elements), button("Eliminar cuenta", closeSel, ""))
	ask := panel.Page
	ask.Fingerprint, ask.Dialog = "fp:panel+ask", true
	ask.Elements = append(slices.Clone(ask.Elements), button("Sí, eliminar", yesSel, ""), button("No", "#no", ""))
	ran := 0
	panel.Clicks = map[string]exploretest.Click{closeSel: {Page: ask},
		yesSel: {Path: "/login", Do: func(*exploretest.Site) { ran++ }}}
	site.Pages["/panel"] = panel
	res, _ := exploredReset(t, site)
	d, ok := destructiveOf(res.Report, "Eliminar cuenta")
	require.True(t, ok)
	assert.True(t, d.Executed)
	assert.Equal(t, 1, ran)
	assert.Contains(t, site.Events(), "confirm /panel "+yesSel)
}

// TestEXP04_1_NoResetNoDestruction: without a way to reset the database, destructive actions are
// reported and never run.
func TestEXP04_1_NoResetNoDestruction(t *testing.T) {
	site := deleteSite()
	res := explored(t, site, adminInput())
	d, ok := destructiveOf(res.Report, "Eliminar")
	require.True(t, ok)
	assert.False(t, d.Executed)
	assert.NotEmpty(t, d.Reason)
	assert.Empty(t, res.Report.Resets)
	for _, e := range site.Events() {
		assert.NotContains(t, e, deleteSel)
	}
}

// TestEXP04_1_ResetFailureStops: a failed reset stops the exploration with its error.
func TestEXP04_1_ResetFailureStops(t *testing.T) {
	site := deleteSite()
	res := exploretest.NewResetter(site)
	res.Fail = errors.New("pg_restore failed")
	_, err := explore.New(explore.Deps{Browser: site, Resetter: res}).Explore(context.Background(), adminInput())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pg_restore failed")
}

// TestEXP04_2_SameRunSameGraph (T-EXP-04.2, U part): two explorations of the same site, destructive
// actions included, give the same canonical graph and the same report.
func TestEXP04_2_SameRunSameGraph(t *testing.T) {
	first, _ := exploredReset(t, deleteSite())
	second, _ := exploredReset(t, deleteSite())
	a, err := json.Marshal(first.Model)
	require.NoError(t, err)
	b, err := json.Marshal(second.Model)
	require.NoError(t, err)
	assert.JSONEq(t, string(a), string(b))
	assert.Equal(t, first.Report, second.Report)
}

func actionOf(t *testing.T, res *explore.Result, id string) model.Action {
	t.Helper()
	i := slices.IndexFunc(res.Model.Entities.Actions, func(a model.Action) bool { return a.ID == id })
	require.GreaterOrEqual(t, i, 0, "action %s", id)
	return res.Model.Entities.Actions[i]
}

// CA-EXP-04.1: the delete button of each row of a list does the same to another record, so only one runs; another
// button of the page still does, and all of them are destructive in the model (crud_application).
func TestEXP04_1_OneDeleteOfAList(t *testing.T) {
	site := exploretest.DemoSite()
	list := site.Pages["/clientes"]
	list.Clicks = map[string]exploretest.Click{}
	button := func(name, selector string) {
		list.Page.Elements = append(list.Page.Elements, explore.Element{Role: "button", Name: name, Tag: "button",
			Type: "button", Selector: selector})
		list.Clicks[selector] = exploretest.Click{Path: "/clientes", Page: explore.Page{}}
	}
	for _, row := range []string{"1", "2", "3"} {
		button("Eliminar", "tr:nth-of-type("+row+") button")
	}
	button("Eliminar todos", "#all")
	site.Pages["/clientes"] = list

	res, _ := exploredReset(t, site)

	ran := map[string]int{}
	for _, d := range res.Report.Destructive {
		if d.Route != "/clientes" {
			continue // the customer has a button of its own
		}
		if d.Executed {
			ran[d.Name]++
		} else {
			assert.Contains(t, d.Reason, "another record")
		}
		assert.True(t, actionOf(t, res, d.Action).Destructive)
	}
	assert.Equal(t, map[string]int{"Eliminar": 1, "Eliminar todos": 1}, ran)
}

package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

const searchSel = "#buscar"

// looseSite is formSite plus a search box and its button on the list of customers, both outside any <form>: the
// way a page that sends its data with a script is written. The server answers a search without text with a message.
func looseSite() *exploretest.Site {
	site := formSite()
	list := site.Pages["/clientes"]
	q := exploretest.Input("Buscar", "q", "text", "", false)
	btn := exploretest.Button("Buscar", "")
	btn.Selector = searchSel
	list.Page.Elements = append(list.Page.Elements, q, btn)
	validate := func(v map[string]string) map[string]string {
		if v["#f-q"] == "" {
			return map[string]string{"#f-q": "Escribe qué buscar."}
		}
		return nil
	}
	list.Forms = map[string]exploretest.Form{searchSel: {Next: "/clientes", Validate: validate}}
	site.Pages["/clientes"] = list
	return site
}

// TestEXP03_LooseControlsAreProbed: a button outside any <form> and the controls outside any <form> are probed like a
// form (HU-EXP-03), so the empty search shows its message.
func TestEXP03_LooseControlsAreProbed(t *testing.T) {
	res := explored(t, looseSite(), adminInput())
	got := probesOf(res.Report, "/clientes")
	require.NotEmpty(t, got, "the loose controls of the list are probed")
	for _, p := range got {
		assert.Equal(t, searchSel, p.Form)
	}
	assert.Equal(t, "empty", got[0].Kind)
	assert.False(t, got[0].Accepted)
	require.NotEmpty(t, got[0].Messages)
	assert.Equal(t, "Escribe qué buscar.", got[0].Messages[0].Text)
}

// HU-EXP-03: a button of the bar does not send the controls of the content, and one beside its own control does
// (inventory-management-system).
func TestEXP03_ButtonOfTheBarIsNotOfTheContent(t *testing.T) {
	site := looseSite()
	list := site.Pages["/clientes"]
	const bar, find = "body > nav > button", "body > header > div > button"
	field := exploretest.Input("Ir a", "goto", "text", "", false)
	field.Selector = "body > header > div > input"
	theme, open := exploretest.Button("Tema", ""), exploretest.Button("Ir", "")
	theme.Selector, open.Selector = bar, find
	list.Page.Elements = append(list.Page.Elements, theme, open, field)
	list.Forms[find], list.Forms[bar] = exploretest.Form{Next: "/panel"}, exploretest.Form{Next: "/panel"}
	site.Pages["/clientes"] = list

	res := explored(t, site, adminInput())

	forms := map[string]bool{}
	for _, p := range probesOf(res.Report, "/clientes") {
		forms[p.Form] = true
	}
	assert.Equal(t, map[string]bool{searchSel: true, find: true}, forms)
	for _, p := range site.Probes() {
		if p.Submit == find {
			require.Len(t, p.Fills, 1)
			assert.Equal(t, field.Selector, p.Fills[0].Selector)
		}
	}
}

// muteSite answers the submissions of the buttons in mute with nothing: neither a request nor a message.
type muteSite struct {
	*exploretest.Site
	mute string
}

func (s muteSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return muteTab{Tab: tab, site: s}, err
}

type muteTab struct {
	explore.Tab
	site muteSite
}

func (t muteTab) Probe(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	if submit != t.site.mute {
		return t.Tab.Probe(ctx, fills, submit)
	}
	page, err := t.Visit(ctx, t.site.Base+"/clientes/nuevo")
	page.Requests, page.Status = nil, 0
	return page, err
}

// CA-EXP-07.1: a button that sends nothing and says nothing, as the one that sorts a list, is not sent with wrong
// values too: ordering spent its whole time in them.
func TestEXP07_1_ButtonThatSendsNothing(t *testing.T) {
	route := "/clientes/nuevo"
	for mute, want := range map[string][]string{saveSel: {"empty", "valid"},
		"other": {"empty", "invalid", "boundary", "valid"}} {
		res, err := explore.New(explore.Deps{Browser: muteSite{formSite(), mute}}).
			Explore(context.Background(), adminInput())

		require.NoError(t, err)
		var kinds []string
		for _, p := range probesOf(res.Report, route) {
			kinds = append(kinds, p.Kind)
		}
		assert.Equal(t, want, kinds)
	}
}

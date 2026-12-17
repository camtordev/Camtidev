package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

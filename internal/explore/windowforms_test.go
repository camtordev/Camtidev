package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// windowSite has a list whose button opens a window with the form of a new record.
func windowSite(fields ...explore.Element) (*exploretest.Site, explore.Element) {
	site := exploretest.DemoSite()
	open, save := exploretest.Button("Nuevo", ""), exploretest.Button("Guardar", "div.window form")
	open.Popup = "dialog"
	search := exploretest.Input("Buscar", "q", "text", "", false)
	list := explore.Page{Title: "Marcas", Fingerprint: "fp:marcas", Elements: []explore.Element{search, open}}
	window := list
	window.Fingerprint = "fp:marcas-ventana"
	window.Elements = append(append([]explore.Element{search, open}, fields...), save)
	site.Pages["/marcas"] = exploretest.SitePage{Page: list,
		Clicks: map[string]exploretest.Click{open.Selector: {Page: window}},
		Forms:  map[string]exploretest.Form{save.Selector: {Next: "/marcas"}}}
	return site, open
}

// CA-EXP-03.1: the form of a window is probed as the one of a page, opening the window each time (ordering). The
// controls of the page behind it are not its fields.
func TestEXP03_1_FormOfAWindow(t *testing.T) {
	name := exploretest.Input("Nombre", "name", "text", "div.window form", true)
	site, open := windowSite(name)
	in := adminInput()
	in.Routes = append(in.Routes, "/marcas")

	res := explored(t, site, in)

	assert.Len(t, probesOf(res.Report, "/marcas"), 4)
	opened := 0
	for _, c := range site.Clicks() {
		if c == "/marcas "+open.Selector {
			opened++
		}
	}
	assert.GreaterOrEqual(t, opened, 5, "once to see it and once for each submission")
	for _, p := range site.Probes() {
		for _, f := range p.Fills {
			assert.NotContains(t, f.Selector, "q")
		}
	}
}

// CA-EXP-03.1: a window that changes the password of who uses it is not sent: the role would lose its account. One that
// creates another user is.
func TestEXP03_1_WindowWithAPassword(t *testing.T) {
	key := exploretest.Input("Clave", "password", "password", "div.window form", true)
	again := exploretest.Input("Repetir", "password2", "password", "div.window form", true)
	name := exploretest.Input("Nombre", "name", "text", "div.window form", true)
	mail := exploretest.Input("Correo", "email", "email", "div.window form", true)
	in := adminInput()
	in.Routes = append(in.Routes, "/marcas")

	own, _ := windowSite(key, again)
	assert.Empty(t, probesOf(explored(t, own, in).Report, "/marcas"))
	other, _ := windowSite(name, mail, key)
	assert.NotEmpty(t, probesOf(explored(t, other, in).Report, "/marcas"))
}

package explore_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// HU-EXP-03: the form of each row of a list asks for the same, so one is sent for all; another form of the page, with
// other fields or sent somewhere else, is sent too (hotel-django spent its time in the rows of its stock).
func TestEXP03_1_OneFormForAllTheRows(t *testing.T) {
	site := exploretest.DemoSite()
	page := exploretest.SitePage{Page: explore.Page{Title: "Almacén", Fingerprint: "fp:almacen"},
		Forms: map[string]exploretest.Form{}}
	add := func(form, field, to string) {
		input := exploretest.Input("Cantidad", field, "number", form, true)
		input.Selector, input.Sends = form+" input", "POST "+site.Base+to
		button := exploretest.Button("Guardar", form)
		page.Page.Elements = append(page.Page.Elements, input, button)
		page.Forms[button.Selector] = exploretest.Form{Next: "/clientes"}
	}
	for i := range 5 {
		add(fmt.Sprintf("tr:nth-of-type(%d) > form", i+1), "quantity", fmt.Sprintf("/almacen/%d", i+1))
	}
	add("tr:nth-of-type(6) > form", "quantity", "/pedidos")
	add("tr:nth-of-type(7) > form", "minimum", "/almacen/7")
	site.Pages["/almacen"] = page
	in := adminInput()
	in.Routes = append(in.Routes, "/almacen")

	res := explored(t, site, in)

	sent := map[string]bool{}
	for _, p := range probesOf(res.Report, "/almacen") {
		sent[p.Form] = true
	}
	assert.Len(t, sent, 3, "one of the five rows and the other two forms")
}

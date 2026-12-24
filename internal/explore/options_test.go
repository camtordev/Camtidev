package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// HU-EXP-02: the options of a select are recorded with its field, so a question about its values has an answer.
func TestEXP02_OptionsOfASelect(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages[site.Landing]
	panel.Page.Elements = append(panel.Page.Elements, explore.Element{Role: "combobox", Name: "País", Tag: "select",
		Field: "pais", Selector: "#pais", Options: []string{"Perú", "Corea, República de"}})
	site.Pages[site.Landing] = panel

	res := explored(t, site, demoInput())

	var options []string
	for _, c := range res.Model.Claims {
		if c.Predicate == "options" {
			options = append(options, c.Value)
		}
	}
	assert.Equal(t, []string{"Perú,Corea; República de"}, options, "once, whatever the roles that see it")
}

// HU-EXP-02: every radio button of a group carries the labels of the group, and its field gets them once, with the
// commas of a label handled as in a select. A lone checkbox carries none and its field has no options.
func TestEXP02_OptionsOfAGroup(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages[site.Landing]
	labels := []string{"Al contado", "Crédito, 30 días"}
	for _, l := range labels {
		panel.Page.Elements = append(panel.Page.Elements, explore.Element{Role: "radio", Name: l, Label: l,
			Tag: "input", Type: "radio", Field: "pago", Selector: "#pago-" + l, Options: labels})
	}
	panel.Page.Elements = append(panel.Page.Elements, explore.Element{Role: "checkbox", Name: "Activo",
		Tag: "input", Type: "checkbox", Field: "activo", Selector: "#activo"})
	site.Pages[site.Landing] = panel

	m := built(t, explored(t, site, demoInput()))

	screen := model.ScreenID(site.Landing, "GET")
	options := map[string][]string{}
	for _, f := range m.Fields {
		if f.Screen == screen {
			options[f.Name] = f.Options
		}
	}
	assert.Equal(t, map[string][]string{"pago": {"Al contado", "Crédito; 30 días"}, "activo": nil}, options)
}

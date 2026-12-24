package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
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

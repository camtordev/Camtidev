package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-03.1: the empty submission chooses nothing, and the others choose what the form needs to be accepted.
func TestEXP03_1_ChoicesOfAForm(t *testing.T) {
	elements := []Element{
		{Tag: "select", Field: "kind", Selector: "#kind", Form: "f"},
		{Tag: "input", Type: "radio", Field: "sex", Selector: "#m", Form: "f"},
		{Tag: "input", Type: "radio", Field: "sex", Selector: "#w", Form: "f"},
		{Tag: "input", Type: "checkbox", Field: "news", Selector: "#news", Form: "f"},
		{Tag: "input", Type: "checkbox", Field: "terms", Selector: "#terms", Form: "f", Required: true},
		{Tag: "input", Type: "file", Field: "photo", Selector: "#photo", Form: "other", Required: true},
	}
	f := form{fields: formFields(elements, "f"), choices: formChoices(elements, "f")}

	empty, _ := probeFills(probeEmpty, f, nil, "")
	valid, _ := probeFills(probeValid, f, map[string]string{"kind": "x"}, "")

	assert.Equal(t, []Fill{{Selector: "#kind"}}, empty)
	assert.Equal(t, []Fill{{Selector: "#kind", Value: "x", Choose: true}, {Selector: "#m", Choose: true},
		{Selector: "#terms", Choose: true}}, valid)
}

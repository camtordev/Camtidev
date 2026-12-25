package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-03.1: the keys that a library makes, the numbered codes of the records and the options without a value of
// their own are no closed set, and an input that takes every file says nothing.
func TestEXP03_OptionsThatAreNoRule(t *testing.T) {
	for _, values := range [][]string{{"on", "on"}, {"cl9ebqhxk00003b600tymydho", "cl9ebqhxk00013b60abcdefgh"},
		{"V1StGXR8_Z5jdHi6B-myT", "aB3xYz9QwErTy7UiOpLk1"}, {"INV-0001", "INV-0002"}, {"P001", "P002"}} {
		assert.Empty(t, attributeRules(Element{Values: values}), values)
	}
	assert.Len(t, attributeRules(Element{Values: []string{"level1", "utf-8", "payment_method_2"}}), 1)
	for _, every := range []string{"*", "*/*"} {
		assert.Empty(t, attributeRules(Element{Type: "file", Accept: every}), every)
	}
}

// CA-EXP-01.2: a button is not followed when its address deletes a record or its name closes the session.
func TestEXP01_2_ButtonsThatAreNotFollowed(t *testing.T) {
	button := func(name, query string) Element {
		return Element{Role: "button", Name: name, Tag: "button", Type: "submit", Form: "#f", Query: query}
	}
	for _, e := range []Element{button("X", `["http://h/items/5/delete",[]]`),
		button("X", `["http://h/index.php",[["action","delete"],["id","5"]]]`),
		button("", `["http://h/delete_item.php",[["id","5"]]]`), button("Cerrar sesión", `["http://h/salir",[]]`),
		button("Log out", `["http://h/bye",[]]`)} {
		assert.Empty(t, opens(nil, e), e.Query)
	}
}

// CA-EXP-03.1: a filter, a list of countries and a list of names in a select are data; the options of a radio group and
// the ones of a field that is a quality of the record are what the code accepts.
func TestEXP03_OptionsThatAreData(t *testing.T) {
	names := []string{"Ana", "Luis"}
	countries := []string{"AR", "BR", "CL", "CO", "EC", "MX", "PE", "UY"}
	for _, e := range []Element{{Values: []string{"asc", "desc"}, Sends: "GET http://h/items"},
		{Values: countries}, {Tag: "select", Field: "customer", Values: names, Options: names}} {
		assert.Empty(t, attributeRules(e), e.Values)
	}
	for _, e := range []Element{{Values: []string{"asc", "desc"}, Sends: "POST http://h/items"},
		{Values: countries[:2]}, {Tag: "input", Type: "radio", Field: "team", Values: names, Options: names},
		{Tag: "select", Field: "status", Values: names, Options: names},
		{Tag: "select", Field: "sort", Values: []string{"Low", "High"}, Options: []string{"Baja", "Alta"}}} {
		assert.Len(t, attributeRules(e), 1, e.Values)
	}
}

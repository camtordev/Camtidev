package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EXP-01.1: the button of a form that is sent with a script counts as its submit button (PhoneCareHub).
func TestEXP01_1_FormSentWithAScript(t *testing.T) {
	input := func(form, kind string) Element {
		return Element{Tag: "input", Role: "textbox", Type: kind, Form: form, Name: kind, Selector: "#" + kind}
	}
	button := func(form, kind, name string) Element {
		return Element{Tag: "button", Role: "button", Type: kind, Form: form, Name: name, Selector: "#" + name}
	}
	page := []Element{input("f", "email"), input("f", "password"), button("f", "button", "Show password"),
		button("f", "button", "Login"), button("f", "button", "Cancel"), button("", "button", "Login With Google")}
	_, ok := findLoginForm(page)
	require.False(t, ok)

	MarkScripted(page)

	form, ok := findLoginForm(page)
	require.True(t, ok)
	assert.Equal(t, "Login", form.submit.Name)
	assert.False(t, page[5].isSubmit(), "it has no password outside the form")

	sent := []Element{input("f", "text"), button("f", "submit", "Save"), button("f", "button", "Preview")}
	MarkScripted(sent)
	assert.False(t, sent[2].isSubmit(), "the form has its own")

	loose := []Element{input("", "email"), input("", "password"), button("", "button", "Sign in"),
		button("", "button", "Dark")}
	MarkScripted(loose)
	assert.True(t, loose[2].isSubmit())
	assert.False(t, loose[3].isSubmit())
}

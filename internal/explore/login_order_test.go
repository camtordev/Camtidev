package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-EXP-01: the elements come in the order of the accessibility tree, not of the document. On the microblog
// login page Chrome lists the "Sign In" button before the inputs; the login form must still be found.
func TestEXP01_LoginFormFoundWhateverTheOrderOfTheElements(t *testing.T) {
	const form = "body > div > form"
	elements := []Element{
		{Tag: "a", Role: "link", Name: "Microblog"},
		{Tag: "input", Type: "submit", Role: "button", Name: "Sign In", Form: form, Selector: "#submit"},
		{Tag: "input", Type: "text", Role: "textbox", Name: "Search", Selector: "#q"},
		{Tag: "input", Type: "text", Role: "textbox", Name: "Username", Form: form, Selector: "#username"},
		{Tag: "input", Type: "password", Role: "textbox", Name: "Password", Form: form, Selector: "#password"},
		{Tag: "input", Type: "checkbox", Role: "checkbox", Name: "Remember Me", Form: form, Selector: "#remember_me"},
	}
	f, ok := findLoginForm(elements)
	require.True(t, ok)
	assert.Equal(t, "#username", f.user.Selector, "the search box is outside the form")
	assert.Equal(t, "#submit", f.submit.Selector)
	assert.Equal(t, 0, f.submitOrdinal, "no element with the same role and name comes before it")
}

// HU-EXP-01: with two text inputs in the form, the one named like a user wins over a captcha or a code.
func TestEXP01_LoginFormPrefersTheUserLikeInput(t *testing.T) {
	elements := []Element{
		{Tag: "input", Type: "text", Role: "textbox", Name: "Código de verificación", Form: "f", Selector: "#code"},
		{Tag: "input", Type: "text", Role: "textbox", Name: "Usuario", Form: "f", Selector: "#login"},
		{Tag: "input", Type: "password", Role: "textbox", Name: "Contraseña", Form: "f", Selector: "#pw"},
		{Tag: "button", Role: "button", Name: "Entrar", Form: "f", Selector: "#go"},
	}
	f, ok := findLoginForm(elements)
	require.True(t, ok)
	assert.Equal(t, "#login", f.user.Selector)
	_, ok = findLoginForm(elements[:3])
	assert.False(t, ok, "no submit button, no login form")
}

// CA-EXP-01.1: a form that says to log in is a login although it asks twice for the password, and both get it; without
// that word two passwords are a sign-up (ECommerceShopingWebsite, whose code repeats the field by a mistake).
func TestEXP01_1_LoginWithTwoPasswords(t *testing.T) {
	elements := []Element{
		{Tag: "input", Type: "text", Role: "textbox", Name: "Username", Form: "f", Selector: "#user"},
		{Tag: "input", Type: "password", Role: "textbox", Name: "Password", Form: "f", Selector: "#pw"},
		{Tag: "input", Type: "password", Role: "textbox", Name: "Passsword", Form: "f", Selector: "#pw2"},
		{Tag: "input", Type: "submit", Role: "button", Name: "Login", Form: "f", Selector: "#go"},
	}

	assert.False(t, onlySignsUp(elements))
	f, ok := findLoginForm(elements)
	require.True(t, ok)
	assert.Equal(t, []Fill{{Selector: "#user", Value: "ana"}, {Selector: "#pw", Value: "x"},
		{Selector: "#pw2", Value: "x"}},
		credentials(f, Role{Login: "ana", Password: "x"}))

	for _, name := range []string{"Send", "Sign up or log in"} {
		elements[3].Name = name
		assert.True(t, onlySignsUp(elements), name)
	}
}

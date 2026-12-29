package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EXP-01.1: a login that asks for the kind of the user gets the one that names the role, and only that one; for a
// role that none names, each one is tried in order (air-ticket-system).
func TestEXP01_1_LoginAsksForTheKindOfUser(t *testing.T) {
	elements := []Element{
		{Tag: "select", Role: "combobox", Name: "User Type", Form: "f", Selector: "#type", Field: "user_type",
			Options: []string{"-- SELECT --", "Customer", "Airline Staff", "Booking Agent"}},
		{Tag: "input", Type: "text", Role: "textbox", Name: "Email", Form: "f", Selector: "#email"},
		{Tag: "input", Type: "password", Role: "textbox", Name: "Password", Form: "f", Selector: "#pw"},
		{Tag: "button", Role: "button", Name: "Login", Form: "f", Selector: "#go"},
	}
	f, ok := findLoginForm(elements)
	require.True(t, ok)

	assert.Equal(t, []Fill{{Selector: "#type", Value: "Airline Staff"}}, f.kindsFor("airline_staff"))
	assert.Len(t, f.kindsFor("user"), 4)
	f.kind = f.kindsFor("customer")
	assert.Equal(t, []Fill{{Selector: "#type", Value: "Customer"}, {Selector: "#email", Value: "ana"},
		{Selector: "#pw", Value: "x"}}, credentials(f, Role{Login: "ana", Password: "x"}))

	radio := func(name, sel string) Element {
		return Element{Tag: "input", Type: "radio", Role: "radio", Name: name, Form: "f", Selector: sel, Field: "as",
			Options: []string{"Admin", "Student"}}
	}
	f, ok = findLoginForm(append([]Element{radio("Admin", "#a"), radio("Student", "#s")}, elements[1:]...))
	require.True(t, ok)
	assert.Equal(t, []Fill{{Selector: "#s", Choose: true}}, f.kindsFor("student"))
	assert.Equal(t, []Fill{{Selector: "#a", Choose: true}}, f.kindsFor("administrator"))
}

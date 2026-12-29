package explore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-03.2: an error away from its field is of the only field that it names; one that names two, or that names no
// rule, is of nobody.
func TestNamedOnce(t *testing.T) {
	fields := []Element{{Field: "username", Name: "User name"}, {Field: "email", Name: "Correo"},
		{Field: "x", Name: "Id"}}
	got := func(texts ...string) map[string]string { return namedOnce(fields, form{fields: fields}, texts) }

	assert.Equal(t, map[string]string{"username": "This username is already taken.",
		"email": "No account with that email exists."},
		got("This username is already taken.", "No account with that email exists."))
	assert.Empty(t, got("The username or the email is already in use.", "This username cannot be invalid here",
		"Your usernames are already taken"))

	fields = []Element{{Field: "passwordOld", Name: "Old", Type: "password", Tag: "input"},
		{Field: "passwordNew", Name: "New", Type: "password", Tag: "input"},
		{Field: "passwordRepeat", Name: "Again", Type: "password", Tag: "input"}}
	assert.Equal(t, map[string]string{"passwordNew": "Password must be at least 6 characters long"},
		got("Password must be at least 6 characters long"))
}

// HU-EXP-08: the clicks have a head start and, after it, the time is shared with the forms.
func TestTurns(t *testing.T) {
	assert.True(t, turns{clicks: time.Minute}.clicksFirst())
	assert.False(t, turns{clicks: headStart + time.Second}.clicksFirst())
	assert.True(t, turns{clicks: 5 * time.Minute, forms: 4 * time.Minute}.clicksFirst())
}

// CA-EXP-03.2: a message about an address that nobody has says that it must exist, as Jail-Vms does.
func TestEXP03_2_AddressThatDoesNotExist(t *testing.T) {
	assert.Regexp(t, existsMessage, "Email does not exist in our records.")
	assert.Regexp(t, existsMessage, "No account with that email exists.")
	assert.NotRegexp(t, existsMessage, "The email must exist in one place and does not repeat")
}

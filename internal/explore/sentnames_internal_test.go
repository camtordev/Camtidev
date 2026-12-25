package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-03.2: a password and its confirmation have the same value, so only their names tell them apart. When they do
// not, no name is made up.
func TestEXP03_2_NamesOfEqualValues(t *testing.T) {
	fields := []Element{{Selector: "a", Field: "password", Guessed: true},
		{Selector: "b", Field: "verify_password", Guessed: true}}
	fills := []Fill{{Selector: "a", Value: "x1"}, {Selector: "b", Value: "x1"}}
	names := func(sent ...string) map[string]string {
		var body []Sent
		for _, s := range sent {
			body = append(body, Sent{Name: s, Value: "x1"})
		}
		return sentAs(fields, fills, body)
	}

	assert.Equal(t, map[string]string{"verify_password": "password_confirmation"},
		names("user[password]", "user[password_confirmation]"))
	assert.Empty(t, names("secret", "again"))
	assert.Empty(t, names())
}

package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-03.1: the unique rule is probed with an address of a record of the same kind; the one of a user is free for a
// customer (F-LAR).
func TestEXP03_1_TakenEmailOfTheClosestPage(t *testing.T) {
	r := &run{emails: map[string]string{}}
	assert.Empty(t, r.takenEmail("/customers/create"))
	r.noteEmails("/users", Page{Text: []string{"admin@a.test staff@a.test"}})
	assert.Equal(t, "admin@a.test", r.takenEmail("/customers/create"))
	r.noteEmails("/customers", Page{Text: []string{"Bruno bruno@c.test", "ana@c.test"}})
	assert.Equal(t, "ana@c.test", r.takenEmail("/customers/create"))
	assert.Equal(t, "admin@a.test", r.takenEmail("/users/{id}/edit"))
}

// CA-EXP-07.2: an address that a form already registered is not sent again as a valid value.
func TestEXP07_2_RegisteredEmailIsNotSentAgain(t *testing.T) {
	r := &run{sent: map[string]bool{}}
	f := form{fields: []Element{{Field: "email", Type: "email"}, {Field: "name"}}}
	values := map[string]string{"email": "rosa@c.test", "name": "Rosa"}
	assert.Equal(t, values, r.unsent(f, values))

	r.noteSent(f, values)

	assert.Equal(t, map[string]string{"email": "rosa2@c.test", "name": "Rosa"}, r.unsent(f, values))
	assert.Equal(t, "rosa@c.test", values["email"])
}

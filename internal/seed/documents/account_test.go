package documents_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/documents"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// people has the users of an application, whose accounts may be closed, and a model that is of no user.
const people = `{"collections":{"users":[],"notes":[]},"errors":[],"models":[
 {"name":"User","collection":"users","uniques":[["email"]],"fields":[` + objectID + `,
  {"name":"email","kind":"string","required":true},{"name":"passwordHash","kind":"string","required":true},
  {"name":"role","kind":"string","enum":["user","admin"]},{"name":"isVerified","kind":"bool"},
  {"name":"status","kind":"string","enum":["disabled","active"]}]},
 {"name":"Note","collection":"notes","uniques":[],"fields":[` + objectID + `,
  {"name":"email","kind":"string","required":true}]}]}`

// CA-DAT-04.1: the test users are documents of the application, with their role and an account that can be used
// (ecommerce-ssr-express). A user that no model takes is not said to be there.
func TestDAT04_1_TestUsersAsDocuments(t *testing.T) {
	node := &fakeNode{description: people}
	var made []string

	_, err := documents.Run(context.Background(), documents.Config{Runner: node, Seed: 7, Lang: "es", Rows: 5,
		Users: []synth.User{{Login: "ana@example.com", Password: "h1", Role: "admin"},
			{Login: "luis@example.com", Password: "h2", Role: "user"}},
		Made: func(login string) { made = append(made, login) }})

	require.NoError(t, err)
	require.Len(t, node.docs["User"], 5)
	for i, want := range []doc{{"email": "ana@example.com", "passwordHash": "h1", "role": "admin"},
		{"email": "luis@example.com", "passwordHash": "h2", "role": "user"}} {
		got := node.docs["User"][i]
		for name, value := range want {
			assert.Equal(t, value, got[name], name)
		}
		assert.Equal(t, "active", got["status"])
		assert.Equal(t, true, got["isVerified"])
	}
	assert.NotContains(t, node.docs["Note"][0]["email"], "ana@")
	assert.Equal(t, []string{"ana@example.com", "luis@example.com"}, made)
}

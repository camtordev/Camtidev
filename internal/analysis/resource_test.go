package analysis_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

// CA-ANA-03.1: a form that is sent to the address of a collection gets the rules of its data model, also when that
// model only declares rules for some of its fields (MongoDB-Chat-App).
func TestFieldClaims_DataModelOfTheAddress(t *testing.T) {
	var m model.Model
	page(&m, "/chats/new", "from", "msg")
	page(&m, "/chats/{id}/edit", "msg")
	page(&m, "/search", "msg")
	facts := []analysis.Fact{fact("entity:Chat.msg", "field", "text"), fact("entity:Chat.msg", "rule:maxLength", "50"),
		fact("entity:BlogEntry.msg", "rule:maxLength", "9")}
	sent := func(route, field, to string) model.Claim {
		return model.Claim{Subject: model.FieldID(model.ScreenID(route, "GET"), field),
			Predicate: analysis.PredicateSends, Value: to}
	}

	claims := analysis.FieldClaims(facts, &m, []model.Claim{sent("/chats/new", "msg", "POST /chats"),
		sent("/chats/new", "from", "POST /chats"), sent("/chats/{id}/edit", "msg", "PUT /chats/{id}"),
		sent("/search", "msg", "GET /chats")})

	assert.ElementsMatch(t, []string{"/chats/new#msg rule:maxLength=50", "/chats/{id}/edit#msg rule:maxLength=50"},
		joined(m, claims))

	claims = analysis.FieldClaims(facts, &m, []model.Claim{sent("/search", "msg", "POST /blog-entries/add")})
	assert.Empty(t, claims, "the last part is no collection")
	claims = analysis.FieldClaims(facts, &m, []model.Claim{sent("/search", "msg", "POST /blog-entries")})
	assert.Equal(t, []string{"/search#msg rule:maxLength=9"}, joined(m, claims))
}

// CA-ANA-03.1: the rule "confirmed" of Laravel, on the password, is also one of the field that repeats it.
func TestFieldClaims_RepeatedField(t *testing.T) {
	var m model.Model
	page(&m, "/register", "password", "password_confirmation")
	facts := []analysis.Fact{fact("route:POST /register", "route", "R@store"),
		fact("field:R@store.password", "rule:custom", "equalTo:password_confirmation")}

	written := []analysis.Fact{facts[0], fact("field:R@store.password", "rule:custom", "confirmed")}
	assert.Contains(t, joined(m, analysis.FieldClaims(written, &m, nil)),
		"/register#password_confirmation rule:custom=equalTo:password", "as the file of the rules has it")
	assert.ElementsMatch(t, []string{"/register#password rule:custom=equalTo:password_confirmation",
		"/register#password_confirmation rule:custom=equalTo:password"},
		joined(m, analysis.FieldClaims(facts, &m, nil)))
}

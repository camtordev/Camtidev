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

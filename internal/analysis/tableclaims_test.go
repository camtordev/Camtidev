package analysis_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

// CA-ANA-03.1: a value that only the database lets nobody repeat is a rule of the forms that save it, and not of the
// ones that ask who the user is, that search, or that are about something else (Anime-WebSite).
func TestFieldClaims_UniqueInTheDatabase(t *testing.T) {
	facts := []analysis.Fact{
		fact("table:users.user_id", "field", ""), fact("table:users.user_email", "rule:unique", ""),
		fact("table:users.user_name", "rule:unique", ""), fact("table:users.password", "field", ""),
		fact("table:users.age", "field", ""), fact("table:contacts.user_email", "rule:unique", ""),
		fact("table:contacts.message", "field", ""),
		fact("route:GET /mine", "route.form", "Mine"), fact("field:Mine.user_email", "rule:unique", "")}
	var m model.Model
	page(&m, "/users/create", "userEmail", "user[user_name]", "password", "age")
	page(&m, "/enter", "user_name", "password")
	page(&m, "/users/login", "user_name", "age")
	page(&m, "/find", "user_name", "user_email")
	page(&m, "/products", "user_email", "title", "price", "stock")
	page(&m, "/mine", "user_email", "user_name", "password", "age")
	var seen []model.Claim
	for _, f := range m.Fields {
		switch {
		case f.Name == "password":
			seen = append(seen, model.Claim{Subject: f.ID, Predicate: "type", Value: "password"})
		case f.Screen == model.ScreenID("/find", "GET"):
			seen = append(seen, model.Claim{Subject: f.ID, Predicate: analysis.PredicateSends, Value: "GET /find"})
		}
	}

	assert.ElementsMatch(t, []string{"/users/create#userEmail rule:unique=",
		"/users/create#user[user_name] rule:unique=", "/mine#user_email rule:unique=", "/mine#user_name rule:unique="},
		joined(m, analysis.FieldClaims(facts, &m, seen)))
}

// Encargo 6: a value that the database keeps unique only within another record is a rule of the form that saves it,
// and it says within which.
func TestFieldClaims_UniqueWithinAnotherRecord(t *testing.T) {
	facts := []analysis.Fact{fact("table:tags.user_id", "field", ""),
		fact("table:tags.name", "rule:unique", "within:user_id"), fact("table:tags.color", "field", "")}
	var m model.Model
	page(&m, "/tags/create", "name", "color")

	assert.Equal(t, []string{"/tags/create#name rule:unique=within:user_id"},
		joined(m, analysis.FieldClaims(facts, &m, nil)))
}

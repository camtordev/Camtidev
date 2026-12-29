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

// CA-ANA-03.1: what the database demands of a column is a rule of the field that is kept there, whatever its kind: a
// record that must exist, a length, a list. What the page itself shows is not said again, and a password is not kept
// as it is written (DigiTechHealth).
func TestFieldClaims_DemandsOfTheDatabase(t *testing.T) {
	facts := []analysis.Fact{fact("table:visit.patient_id", "rule:exists", "patient,id"),
		fact("table:visit.visit_reason", "rule:maxLength", "80"), fact("table:visit.state", "rule:enum", "open,closed"),
		fact("table:visit.level", "rule:max", "5"), fact("table:patient.name", "field", "")}
	var m model.Model
	page(&m, "/visit/new", "patient", "reason", "state", "level", "other")
	var seen []model.Claim
	for _, f := range m.Fields {
		if f.Name == "level" {
			seen = append(seen, model.Claim{Subject: f.ID, Predicate: "rule:max", Value: "3"})
		}
	}

	assert.ElementsMatch(t, []string{"/visit/new#patient rule:exists=patient,id",
		"/visit/new#reason rule:maxLength=80", "/visit/new#state rule:enum=open,closed"},
		joined(m, analysis.FieldClaims(facts, &m, seen)))
}

// CA-ANA-03.1: a page that makes a person with its account saves two records, and the password tells it; between two
// tables that fit, the address says which one it is, and without it only what both demand is a rule.
func TestFieldClaims_WhichTableAPageSaves(t *testing.T) {
	facts := []analysis.Fact{fact("table:doctor.name", "field", ""), fact("table:doctor.contact", "rule:unique", ""),
		fact("table:doctor.user_id", "rule:exists", "users,id"), fact("table:users.username", "rule:unique", ""),
		fact("table:users.password_hash", "field", ""),
		fact("table:nurse.name", "rule:maxLength", "40"), fact("table:nurse.contact", "rule:unique", "")}
	var m model.Model
	page(&m, "/doctor/add", "name", "contact", "username", "password", "confirm")
	page(&m, "/staff", "name", "contact")
	var seen []model.Claim
	for _, f := range m.Fields {
		if f.Name == "password" || f.Name == "confirm" {
			seen = append(seen, model.Claim{Subject: f.ID, Predicate: "type", Value: "password"})
		}
	}

	assert.ElementsMatch(t, []string{"/doctor/add#contact rule:unique=", "/doctor/add#username rule:unique=",
		"/staff#contact rule:unique="}, joined(m, analysis.FieldClaims(facts, &m, seen)))
}

// CA-ANA-03.1: the data model of the table that a page saves is checked by the library that saves it, whatever the form
// says (Computer-Spare-Parts-buying-Market); what the column already demands stays as the database says it.
func TestFieldClaims_DataModelOfTheTable(t *testing.T) {
	facts := []analysis.Fact{fact("table:users.first_name", "field", ""),
		fact("table:users.phone", "rule:maxLength", "15"), fact("field:User.firstName", "rule:maxLength", "50"),
		fact("field:User.zip", "rule:maxLength", "20"),
		fact("field:Order.firstName", "rule:maxLength", "9"), fact("table:orders.total", "field", "")}
	var m model.Model
	page(&m, "/join", "firstName", "phone", "notes")

	assert.ElementsMatch(t, []string{"/join#firstName rule:maxLength=50", "/join#phone rule:maxLength=15"},
		joined(m, analysis.FieldClaims(facts, &m, nil)))
}

// CA-ANA-03.1: between two tables with the same columns, the page saves the one that the system is about.
func TestFieldClaims_MainOfTwoTables(t *testing.T) {
	facts := []analysis.Fact{fact("table:admin.name", "rule:maxLength", "30"), fact("table:admin.phone", "field", ""),
		fact("table:users.name", "rule:maxLength", "50"), fact("table:users.phone", "field", ""),
		fact("table:orders.user_id", "rule:exists", "users,id")}
	var m model.Model
	page(&m, "/join", "name", "phone")

	assert.Equal(t, []string{"/join#name rule:maxLength=50"}, joined(m, analysis.FieldClaims(facts, &m, nil)))
}

// CA-ANA-03.1: a page that nobody could open, as the registration of mini-digi, gets what the database demands of the
// fields that its form declares.
func TestFieldClaims_DatabaseOfAPageNobodyOpened(t *testing.T) {
	facts := []analysis.Fact{fact("table:auth_user.username", "rule:unique", ""),
		fact("table:auth_user.email", "field", ""), fact("table:auth_user.password", "field", ""),
		fact("route:GET /signup", "route.form", "SignupForm"), fact("field:SignupForm.username", "field", "text"),
		fact("field:SignupForm.email", "field", "email"), fact("field:SignupForm.password1", "field", "password")}
	m := model.Model{Screens: []model.Screen{
		{ID: model.ScreenID("/signup", "GET"), Route: "/signup", Method: "GET"}}}

	assert.Contains(t, joined(m, analysis.FieldClaims(facts, &m, nil)), "/signup#username rule:unique=")
}

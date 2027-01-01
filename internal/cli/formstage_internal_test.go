package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/model"
)

// What a form of the copy answered goes to the field of its screen, whatever name the parameter of the route has.
func TestObservedRulesReachTheirField(t *testing.T) {
	in := model.Input{Entities: model.Model{
		Screens: []model.Screen{{ID: "s1", Route: "/rooms/{id}/book"}},
		Fields:  []model.Field{{ID: "f1", Screen: "s1", Name: "email"}},
	}, Claims: []model.Claim{
		{Subject: "f1", Predicate: "rule:unique"},
		{Subject: "f1", Predicate: "message:unique:en", Value: "Already taken"},
		{Subject: "f1", Predicate: "rule:maxLength"},
		{Subject: "f1", Predicate: "type", Value: "email"},
	}}
	forms := rulesOfFields(in)
	want := []live.Rule{{Type: "unique", Message: "Already taken"}}
	assert.Equal(t, want, forms["/rooms/{id}/book"].Rules["email"], "a limit without its value says nothing")

	form := forms["/rooms/{id}/book"]
	form.Refuses = []string{"The room is taken on those dates", "Ana Rojas has it"}
	forms["/rooms/{id}/book"] = form
	page := &live.Page{Fields: []live.Field{{Name: "email"}}}
	observe(&live.Result{Pages: map[string]*live.Page{"/rooms/{room}/book": page}}, forms,
		func(s string) bool { return s != "Ana Rojas has it" })
	assert.Equal(t, want, page.Fields[0].Observed)
	assert.Equal(t, []string{"The room is taken on those dates"}, page.Refuses, "data of a person stays out")
}

// A message of success is not a refusal: the submission with good values tells them apart.
func TestRefusalIsNotTheSuccess(t *testing.T) {
	probe := func(kind, landed string, says ...string) explore.ProbeRecord {
		return explore.ProbeRecord{Role: "user", Route: "/new", Form: "b", Kind: kind, Landed: landed, Says: says,
			Accepted: kind != "empty"}
	}
	all := []explore.ProbeRecord{probe("empty", "/new", "Name can't be blank"),
		probe("boundary", "/rooms/{id}", "Room: 1"),
		probe("valid", "/rooms/{id}", "Room: 2"), probe("repeated", "/new", "Already booked")}
	assert.Equal(t, []string{"Name can't be blank"}, refusalOf(all[0], all))
	assert.Empty(t, refusalOf(all[1], all), "it ended where the good one did")
	assert.Empty(t, refusalOf(all[2], all))
	assert.Equal(t, []string{"Already booked"}, refusalOf(all[3], all))

	same := []explore.ProbeRecord{probe("invalid", "/new", "Saved"), probe("valid", "/new", "Saved")}
	assert.Empty(t, refusalOf(same[0], same))

	late := []explore.ProbeRecord{probe("boundary", "/rooms/{id}", "Room: 1"), probe("valid", "/new")}
	late[1].Accepted = false
	assert.Empty(t, refusalOf(late[0], late), "the good one came late: this one was taken")
}

func TestMessageWithAnotherNumberIsTheSame(t *testing.T) {
	rules := []live.Rule{{Type: "maxLength", Value: "10", Message: "At most 10 characters (it has 256)"}}
	assert.True(t, explains(rules, "At most 10 characters (it has 11)"))
	assert.False(t, explains(rules, "Already booked"))
}

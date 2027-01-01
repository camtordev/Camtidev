package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
)

// shySite has a form that only says the first thing that is missing, and that refuses a name it already has.
type shySite struct{ saved map[string]bool }

func (s *shySite) Open(context.Context) (explore.Tab, error) { return &shyTab{site: s}, nil }

type shyTab struct {
	explore.Tab
	site *shySite
}

func shyPage(text ...string) explore.Page {
	input := func(name string) explore.Element {
		return explore.Element{Tag: "input", Type: "text", Role: "textbox", Name: name, Field: name,
			Selector: "#" + name, Form: "form"}
	}
	return explore.Page{URL: "http://app.test/new", Status: 200, Title: "New", Fingerprint: "new", Text: text,
		Requests: []explore.Request{{Method: "GET", URL: "http://app.test/new", Type: "Document", Status: 200}},
		Elements: []explore.Element{input("city"), input("street"), input("phone"),
			{Tag: "button", Type: "submit", Role: "button", Name: "Save", Selector: "#save", Form: "form"}}}
}

func (t *shyTab) Close(context.Context) error { return nil }

func (t *shyTab) Visit(context.Context, string) (explore.Page, error) { return shyPage(), nil }

func (t *shyTab) Probe(_ context.Context, fills []explore.Fill, _ string) (explore.Page, error) {
	got := map[string]string{}
	for _, f := range fills {
		got[f.Selector] = f.Value
	}
	switch {
	case got["#city"] == "":
		return shyPage("The city is required"), nil
	case got["#street"] == "":
		return shyPage("The street is required"), nil
	case t.site.saved[got["#city"]]:
		return shyPage("We already have one there"), nil
	}
	t.site.saved[got["#city"]] = true
	return shyPage("Saved for you"), nil
}

// Every field that is needed is found although the server names one at a time, and what it says when the same is sent
// twice is kept.
func TestFormThatNamesOneFieldAtATime(t *testing.T) {
	res, err := explore.New(explore.Deps{Browser: &shySite{saved: map[string]bool{}}}).Explore(t.Context(),
		explore.Input{BaseURL: "http://app.test", Routes: []string{"/new"}, Only: []string{"/new"}, Forms: true,
			Roles: []explore.Role{{Name: explore.AnonymousRole}}})
	require.NoError(t, err)
	names := map[string]string{}
	for _, f := range res.Model.Entities.Fields {
		names[f.ID] = f.Name
	}
	needed := map[string]bool{}
	for _, c := range res.Model.Claims {
		if c.Predicate == "rule:"+string(model.RuleRequired) {
			needed[names[c.Subject]] = true
		}
	}
	assert.Equal(t, map[string]bool{"city": true, "street": true}, needed)
	var again []string
	for _, p := range res.Report.Probes {
		if p.Kind == "repeated" {
			again = p.Says
		}
	}
	assert.Equal(t, []string{"We already have one there"}, again)
	unique := map[string]bool{}
	for _, c := range res.Model.Claims {
		if c.Predicate == "rule:"+string(model.RuleUnique) {
			unique[names[c.Subject]] = true
		}
	}
	assert.Equal(t, map[string]bool{"city": true}, unique, "only another city is taken")
}

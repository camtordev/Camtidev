package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// scriptSite sends its forms with a script, as an interface made with Vue: names says how it calls each control.
type scriptSite struct {
	*exploretest.Site
	names map[string]string
}

func (s scriptSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return scriptTab{Tab: tab, site: s}, err
}

type scriptTab struct {
	explore.Tab
	site scriptSite
}

func (t scriptTab) Probe(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	page, err := t.Tab.Probe(ctx, fills, submit)
	body := &explore.Body{}
	for _, f := range fills {
		body.Sent = append(body.Sent, explore.Sent{Name: t.site.names[f.Selector], Value: f.Value})
	}
	page.Requests = append(page.Requests, explore.Request{Method: "POST", URL: t.site.Base + "/api/people", Type: "XHR",
		Status: 200, Body: body})
	return page, err
}

// CA-EXP-03.2: a control without a name is called as the request of its form calls it, not as its label, and what the
// page says about it goes with it (ordering). One that has a name keeps it, whatever the request says.
func TestEXP03_2_NamesOfTheRequest(t *testing.T) {
	site := exploretest.DemoSite()
	button := exploretest.Button("Guardar", "form.person")
	guessed := func(label, field, kind string) explore.Element {
		e := exploretest.Input(label, field, kind, "form.person", true)
		e.Guessed = true
		return e
	}
	first, mail := guessed("First name", "first_name", "text"), guessed("Your address", "your_address", "email")
	first.MaxLength = 40
	named := exploretest.Input("Ciudad", "city", "text", "form.person", false)
	site.Pages["/personas"] = exploretest.SitePage{Page: explore.Page{Title: "Personas", Fingerprint: "fp:personas",
		Elements: []explore.Element{first, mail, named, button}},
		Forms: map[string]exploretest.Form{button.Selector: {Next: "/personas"}}}
	in := adminInput()
	in.Routes = append(in.Routes, "/personas")

	res, err := explore.New(explore.Deps{Browser: scriptSite{site, map[string]string{
		first.Selector: "person[firstName]", mail.Selector: "email", named.Selector: "cityId"}}}).
		Explore(context.Background(), in)

	require.NoError(t, err)
	screen := model.ScreenID("/personas", "GET")
	var names []string
	for _, f := range res.Model.Entities.Fields {
		if f.Screen == screen {
			names = append(names, f.Name)
		}
	}
	assert.ElementsMatch(t, []string{"firstName", "email", "city"}, names)
	var rules []string
	for _, c := range res.Model.Claims {
		assert.NotEqual(t, model.FieldID(screen, "first_name"), c.Subject)
		if c.Subject == model.FieldID(screen, "firstName") {
			rules = append(rules, c.Predicate+" "+c.Value)
		}
	}
	assert.Contains(t, rules, "rule:maxLength 40")
	for id, rec := range res.Network {
		assert.Nil(t, rec.Request.Body, id)
	}
}

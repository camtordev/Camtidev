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

// refusingSite answers the forms as an API does, and its page shows nothing of it.
type refusingSite struct{ *exploretest.Site }

func (s refusingSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return refusingTab{Tab: tab, site: s}, err
}

type refusingTab struct {
	explore.Tab
	site refusingSite
}

func (t refusingTab) Probe(ctx context.Context, _ []explore.Fill, _ string) (explore.Page, error) {
	page, err := t.Visit(ctx, t.site.Base+"/entradas")
	page.Status = 422
	page.Requests = []explore.Request{{Method: "POST", URL: t.site.Base + "/api/posts", Type: "XHR", Status: 422,
		Refused: &explore.Body{Sent: []explore.Sent{{Name: "postTitle", Value: "The title field is required."},
			{Name: "category_id", Value: "The category field is required."}, {Name: "_token", Value: "is required"}}}}}
	return page, err
}

// CA-EXP-03.2: the errors that the server answers to a script are the ones of the fields, also when the page does not
// show them; a field that it asks for and has no usual control is one of the screen (super-blog).
func TestEXP03_2_ErrorsOfTheServer(t *testing.T) {
	site := exploretest.DemoSite()
	title, save := exploretest.Input("Post title", "post_title", "text", "form.post", false),
		exploretest.Button("Guardar", "form.post")
	title.Guessed = true
	site.Pages["/entradas"] = exploretest.SitePage{Page: explore.Page{Title: "Entradas", Fingerprint: "fp:entradas",
		Elements: []explore.Element{title, save}}}
	in := adminInput()
	in.Routes = append(in.Routes, "/entradas")

	res, err := explore.New(explore.Deps{Browser: refusingSite{site}}).Explore(context.Background(), in)

	require.NoError(t, err)
	screen := model.ScreenID("/entradas", "GET")
	var names []string
	for _, f := range res.Model.Entities.Fields {
		if f.Screen == screen {
			names = append(names, f.Name)
		}
	}
	assert.ElementsMatch(t, []string{"post_title", "category_id"}, names)
	for _, name := range names {
		assert.Contains(t, subjectsWith(res.Model.Claims, "rule:required"), model.FieldID(screen, name), name)
	}
}

func subjectsWith(claims []model.Claim, predicate string) []string {
	var out []string
	for _, c := range claims {
		if c.Predicate == predicate {
			out = append(out, c.Subject)
		}
	}
	return out
}

package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// CA-EXP-01.2: a page that opens only for the owner of a record is visited with the record that the role created, found
// at the page where the form led or as the newest of a list (Django-WebApp).
func TestEXP01_2_PagesOfTheOwner(t *testing.T) {
	for _, next := range []string{"/post/18", "/posts"} {
		site := exploretest.DemoSite()
		panel := site.Pages["/panel"]
		panel.Page.Elements = append(panel.Page.Elements, exploretest.Link("Nuevo", "/post/new"),
			exploretest.Link("Primero", "/post/3"))
		site.Pages["/panel"] = panel
		site.Pages["/post/new"] = exploretest.SitePage{Page: explore.Page{Fingerprint: "fp:new",
			Elements: []explore.Element{exploretest.Input("Title", "title", "text", "form.post", true),
				exploretest.Button("Post", "form.post")}},
			Forms: map[string]exploretest.Form{exploretest.Button("Post", "form.post").Selector: {Next: next}}}
		site.Pages["/post/3"] = exploretest.SitePage{Page: explore.Page{Fingerprint: "fp:post"}}
		site.Pages["/post/18"] = exploretest.SitePage{Page: explore.Page{Fingerprint: "fp:post"}}
		site.Pages["/posts"] = exploretest.SitePage{Page: explore.Page{Fingerprint: "fp:posts",
			Elements: []explore.Element{exploretest.Link("Uno", "/post/9"), exploretest.Link("Otro", "/post/18"),
				exploretest.Link("Primero", "/post/3")}}}
		site.Pages["/post/18/update"] = exploretest.SitePage{Page: explore.Page{Fingerprint: "fp:update"}}
		in := adminInput()
		in.Patterns = append(in.Patterns, "/post/{id}", "/post/{id}/update")

		res := explored(t, site, in)

		update := route(t, res.Report, "/post/{id}/update")
		assert.Equal(t, explore.AccessAllowed, update.Access["admin"], next)
		assert.Equal(t, "/post/18/update", update.Sample)
	}
}

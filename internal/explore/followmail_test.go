package explore_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// mailedSite sends a mail when the user of the role asks for another password.
type mailedSite struct {
	*exploretest.Site
	login string
	links []string
}

func (s mailedSite) Links(context.Context) ([]string, error) {
	asked := func(sub exploretest.Submission) bool { return len(sub.Fills) == 1 && sub.Fills[0].Value == s.login }
	if !slices.ContainsFunc(s.Submissions(), asked) {
		return nil, nil
	}
	return s.links, nil
}

type noReset struct{}

func (noReset) Reset(context.Context) error { return nil }

// CA-SIM-03.2, CA-EXP-01.2: the page to choose another password has an address that only the system can make. It is
// asked for as the user who forgot it, and the link of the mail is followed inside the sandbox, whatever its host.
// Without mail or without a way to put the data back, nothing is sent.
func TestEXP01_2_PageBehindTheLinkOfAMail(t *testing.T) {
	mailed := "http://shop.example.com/reset/k9Zq_x?email=a"
	for name, c := range map[string]struct {
		links []string
		reset explore.Resetter
		want  bool
	}{
		"the mail arrives": {links: []string{"http://shop.example.com/", mailed},
			reset: noReset{}, want: true},
		"another link":  {links: []string{"http://shop.example.com/help"}, reset: noReset{}},
		"no data reset": {links: []string{mailed}},
	} {
		t.Run(name, func(t *testing.T) {
			site := exploretest.DemoSite()
			page := func(title, form string, fields ...explore.Element) exploretest.SitePage {
				return exploretest.SitePage{Public: true, Page: explore.Page{Title: title, Fingerprint: "fp:" + title,
					Elements: append(fields, exploretest.Button("Enviar", form))}}
			}
			site.Pages["/forgot"] = page("Olvidé", "form.f",
				exploretest.Input("Correo", "email", "email", "form.f", true))
			site.Pages["/reset/k9Zq_x?email=a"] = page("Nueva clave", "form.r",
				exploretest.Input("Clave", "clave", "password", "form.r", true))
			in := adminInput()
			in.Routes, in.Patterns = append(in.Routes, "/forgot"), append(in.Patterns, "/reset/{id}")
			sender := mailedSite{Site: site, login: in.Roles[0].Login, links: c.links}

			res, err := explore.New(explore.Deps{Browser: site, Outbox: sender, Resetter: c.reset}).
				Explore(context.Background(), in)

			require.NoError(t, err)
			var fields []string
			for _, f := range res.Model.Entities.Fields {
				if f.Screen == model.ScreenID("/reset/{id}", "GET") {
					fields = append(fields, f.Name)
				}
			}
			if !c.want {
				assert.Empty(t, fields)
				return
			}
			assert.Equal(t, []string{"clave"}, fields)
			assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/reset/{id}").Access[explore.AnonymousRole])
		})
	}
}

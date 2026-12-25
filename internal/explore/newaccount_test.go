package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// newcomerSite has a sign-up that opens a session, and a notice that only the account it creates sees: everybody else
// is sent to another page.
type newcomerSite struct {
	*exploretest.Site
	opens bool
}

func (s newcomerSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &newcomerTab{Tab: tab, site: s}, err
}

type newcomerTab struct {
	explore.Tab
	site     newcomerSite
	newcomer bool
}

func (t *newcomerTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if !strings.HasSuffix(url, "/confirmar") || t.newcomer {
		return t.Tab.Visit(ctx, url)
	}
	return t.Tab.Visit(ctx, t.site.Base+"/panel")
}

func (t *newcomerTab) Probe(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	for _, f := range fills {
		if t.site.opens && strings.HasSuffix(f.Selector, "clave") && f.Value != "" {
			t.newcomer = true
			return t.Tab.Visit(ctx, t.site.Base+"/bienvenida")
		}
	}
	return t.Tab.Probe(ctx, fills, submit)
}

func newcomer(opens bool) newcomerSite {
	site := exploretest.DemoSite()
	button := exploretest.Button("Crear cuenta", "form.signup")
	site.Pages["/alta"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Alta", Fingerprint: "fp:alta",
		Elements: []explore.Element{exploretest.Input("Apodo", "nick", "text", "form.signup", true),
			exploretest.Input("Clave", "clave", "password", "form.signup", true), button}},
		Forms: map[string]exploretest.Form{button.Selector: {Next: "/alta"}}}
	site.Pages["/bienvenida"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Hola",
		Fingerprint: "fp:hola"}}
	site.Pages["/confirmar"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Confirma tu correo",
		Fingerprint: "fp:confirmar", Elements: []explore.Element{exploretest.Button("Reenviar", "form.resend")}}}
	return newcomerSite{Site: site, opens: opens}
}

func newcomerStates(res *explore.Result, route string) []model.State {
	var out []model.State
	for _, s := range res.Model.Entities.States {
		if s.Screen == model.ScreenID(route, "GET") {
			out = append(out, s)
		}
	}
	return out
}

// CA-EXP-01.2: the notice to confirm the address sends a confirmed account and a visitor to another page; the account
// that the sign-up created sees it (SafeZone, ordering). No role gets the credit.
func TestEXP01_2_PageOfANewAccount(t *testing.T) {
	in := adminInput()
	in.Routes = append(in.Routes, "/alta", "/confirmar")

	for _, opens := range []bool{true, false} {
		res, err := explore.New(explore.Deps{Browser: newcomer(opens)}).Explore(context.Background(), in)

		assert.NoError(t, err)
		states := newcomerStates(res, "/confirmar")
		if !opens {
			assert.Empty(t, states, "without a session of its own nobody sees it")
			continue
		}
		assert.Len(t, states, 1)
		rep := route(t, res.Report, "/confirmar")
		assert.NotContains(t, rep.Access, "\x00new account")
		assert.Equal(t, explore.AccessDenied, rep.Access["admin"])
		assert.True(t, rep.LoginRequired)
	}
}

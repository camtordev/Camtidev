package explore_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// guestSite sends every logged-in user from /registro to the panel, as the sign-up pages do.
type guestSite struct{ *exploretest.Site }

func (s guestSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return &guestTab{Tab: tab, site: s}, err
}

type guestTab struct {
	explore.Tab
	site   guestSite
	logged bool
}

func (t *guestTab) Visit(ctx context.Context, url string) (explore.Page, error) {
	if t.logged && strings.HasSuffix(url, "/registro") {
		url = t.site.Base + "/panel"
	}
	return t.Tab.Visit(ctx, url)
}

func (t *guestTab) Submit(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	t.logged = true
	return t.Tab.Submit(ctx, fills, submit)
}

// CA-EXP-01.2: a page that sends every logged-in role away is seen without a session, with its fields; the pages that
// need the login stay denied to the visitor.
func TestEXP01_2_PagesForGuestsAreSeenWithoutSession(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/registro"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Registro",
		Fingerprint: "fp:registro", Elements: []explore.Element{
			exploretest.Input("Apodo", "nick", "text", "form.signup", true),
			exploretest.Button("Crear", "form.signup")}}}
	in := adminInput()
	in.Routes = append(in.Routes, "/registro")

	res, err := explore.New(explore.Deps{Browser: guestSite{site}}).Explore(context.Background(), in)

	require.NoError(t, err)
	access := route(t, res.Report, "/registro").Access
	assert.Equal(t, explore.AccessDenied, access["admin"])
	assert.Equal(t, explore.AccessAllowed, access[explore.AnonymousRole])
	var fields []string
	for _, f := range res.Model.Entities.Fields {
		if f.Screen == model.ScreenID("/registro", "GET") {
			fields = append(fields, f.Name)
		}
	}
	assert.Equal(t, []string{"nick"}, fields)
	assert.NotContains(t, route(t, res.Report, "/clientes").Access, explore.AnonymousRole)
	require.Len(t, res.Model.Entities.Roles, 2)
	assert.Equal(t, explore.AnonymousRole, res.Model.Entities.Roles[1].Name)
}

// HU-EXP-02: the login links to the sign-up, which no user of the system can open once inside. The way there is of the
// visitor, and so is the way back to the login.
func TestEXP02_WayFromTheLoginToTheSignUp(t *testing.T) {
	site := exploretest.DemoSite()
	login := site.Pages["/login"]
	login.Page.Elements = append(login.Page.Elements, exploretest.Link("Regístrate", site.Base+"/registro"))
	site.Pages["/login"] = login
	site.Pages["/registro"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Registro",
		Fingerprint: "fp:registro", Elements: []explore.Element{
			exploretest.Link("Ya tengo cuenta", site.Base+"/login")}}}

	res, err := explore.New(explore.Deps{Browser: guestSite{site}}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	m := res.Model.Entities
	screen := map[string]string{}
	for _, s := range m.States {
		screen[s.ID] = s.Screen
	}
	visitor := model.RoleID(explore.AnonymousRole)
	in, up := model.ScreenID("/login", "GET"), model.ScreenID("/registro", "GET")
	var ways [][2]string
	for _, tr := range m.Transitions {
		if from, to := screen[tr.From], screen[tr.To]; from != to && (to == up || to == in) {
			assert.Equal(t, visitor, tr.Role)
			ways = append(ways, [2]string{from, to})
		}
	}
	assert.ElementsMatch(t, [][2]string{{in, up}, {up, in}}, ways)
}

// CA-EXP-03.1: a sign-up open to everybody is probed by a visitor, not by the role, whose session it could replace.
func TestEXP03_1_SignUpIsProbedWithoutSession(t *testing.T) {
	site := exploretest.DemoSite()
	button := exploretest.Button("Crear cuenta", "form.signup")
	site.Pages["/alta"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Alta", Fingerprint: "fp:alta",
		Elements: []explore.Element{exploretest.Input("Apodo", "nick", "text", "form.signup", true),
			exploretest.Input("Clave", "clave", "password", "form.signup", true), button}},
		Forms: map[string]exploretest.Form{button.Selector: {Next: "/alta"}}}
	in := adminInput()
	in.Routes = append(in.Routes, "/alta")

	res := explored(t, site, in)

	probes := probesOf(res.Report, "/alta")
	require.Len(t, probes, 4)
	for _, p := range probes {
		assert.Equal(t, explore.AnonymousRole, p.Role)
	}
	assert.Empty(t, probesOf(res.Report, "/login"), "the login is never probed")
}

// HU-EXP-01: a page that sends a visitor away and lets a role in asks for a login, whatever the code says; a public one
// does not. Nothing is recorded as the access of a role.
func TestEXP01_PagesThatAskForALogin(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/ayuda"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Ayuda", Fingerprint: "fp:ay"}}
	in := demoInput()
	in.CheckGuests = true
	in.Routes = append(in.Routes, "/ayuda")

	res := explored(t, site, in)

	panel := route(t, res.Report, "/panel")
	assert.True(t, panel.LoginRequired)
	assert.NotContains(t, panel.Access, explore.AnonymousRole)
	assert.False(t, route(t, res.Report, "/ayuda").LoginRequired)
}

// HU-EXP-01: when no role can sign in, the pages that anybody sees are still explored, and the failed login is reported
// alone.
func TestEXP01_PublicPagesWhenNoRoleSignsIn(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/ayuda"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Ayuda", Fingerprint: "fp:ay"}}
	in := demoInput()
	in.Routes = append(in.Routes, "/ayuda", "/panel")
	in.CheckGuests = true
	for i := range in.Roles {
		in.Roles[i].Password = "wrong"
	}

	res := explored(t, site, in)

	assert.Len(t, res.Report.Logins, len(in.Roles))
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/ayuda").Access[explore.AnonymousRole])
	assert.Equal(t, explore.AccessDenied, route(t, res.Report, "/panel").Access[explore.AnonymousRole])
}

// CA-EXP-07.1: the time that is left goes first to see every page, also the ones of a visitor, and then to the forms:
// a run cut in the middle of the forms has the sign-up with its field (ordering).
func TestEXP07_1_PagesOfTheVisitorBeforeTheForms(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/registro"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Registro",
		Fingerprint: "fp:registro", Elements: []explore.Element{
			exploretest.Input("Apodo", "nick", "text", "form.signup", true),
			exploretest.Button("Crear", "form.signup")}}}
	in := adminInput()
	in.Routes = append(in.Routes, "/registro")
	in.Limits.Timeout = 60 * time.Second
	clock := &stepClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Second}

	for ; ; in.Limits.Timeout -= time.Second { // the longest time that does not get to the end of the forms
		res, err := explore.New(explore.Deps{Browser: guestSite{site}, Clock: clock}).Explore(context.Background(), in)
		require.NoError(t, err)
		if res.Report.Stopped == "" || len(res.Report.PendingForms) == 0 {
			continue
		}
		assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/registro").Access[explore.AnonymousRole])
		return
	}
}

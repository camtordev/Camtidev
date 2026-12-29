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

// passwordSite is the demo site with a profile: the form of its data next to the change of the password of the user.
func passwordSite(accepts bool) *exploretest.Site {
	site := exploretest.DemoSite()
	home := site.Pages[site.Landing]
	home.Page.Elements = append(home.Page.Elements, exploretest.Link("Perfil", "/perfil"))
	site.Pages[site.Landing] = home
	pass := func(name string) explore.Element { return exploretest.Input(name, name, "password", "form.pass", true) }
	check := func(v map[string]string) map[string]string {
		errs := map[string]string{}
		if !accepts && v["#f-current_password"] != exploretest.AdminPassword {
			errs["#f-current_password"] = "Wrong password."
		} else if !accepts && len(v["#f-new_password"]) < 9 {
			errs["#f-new_password"] = "It must have at least 9 characters"
		}
		return errs
	}
	site.Pages["/perfil"] = exploretest.SitePage{Page: explore.Page{Title: "Perfil", Fingerprint: "fp:perfil",
		Elements: []explore.Element{exploretest.Input("Phone", "phone", "text", "form.data", true),
			exploretest.Button("Save", "form.data"), pass("current_password"), pass("new_password"),
			pass("confirm_password"), exploretest.Button("Change", "form.pass")}},
		Forms: map[string]exploretest.Form{"form.data button[type=submit]": {Next: "/perfil"},
			"form.pass button[type=submit]": {Validate: check, Next: "/perfil"}}}
	return site
}

func explorePasswords(t *testing.T, site *exploretest.Site, r explore.Resetter) *explore.Result {
	t.Helper()
	res, err := explore.New(explore.Deps{Browser: site, Resetter: r}).Explore(context.Background(), adminInput())
	require.NoError(t, err)
	return res
}

// undone counts the resets of the forms: a destructive action, as the one of the demo site, has another one before it.
func undone(res *explore.Result) int {
	n := 0
	for i, r := range res.Report.Resets {
		if r.When == explore.ResetAfter && (i == 0 || res.Report.Resets[i-1].When != explore.ResetBefore) {
			n++
		}
	}
	return n
}

// CA-EXP-03.1: a page with a password keeps its other forms, and the change of the password is sent with the current
// one and a new one that shows its rules, never with valid values.
func TestEXP03_1_ChangeOfTheOwnPassword(t *testing.T) {
	site := passwordSite(false)
	res := explorePasswords(t, site, exploretest.NewResetter(site))
	kinds := map[string][]string{}
	for _, p := range probesOf(res.Report, "/perfil") {
		kinds[p.Form] = append(kinds[p.Form], p.Kind)
	}
	assert.Equal(t, map[string][]string{"form.data button[type=submit]": {"empty", "invalid", "boundary", "valid"},
		"form.pass button[type=submit]": {"empty", "invalid", "boundary"}}, kinds)
	field := model.FieldID(model.ScreenID("/perfil", "GET"), "new_password")
	assert.Equal(t, []string{"9"}, ruleOf(t, built(t, res), field, model.RuleMinLength).Params)
	assert.Zero(t, undone(res), "a refused submission changes nothing")
}

// CA-EXP-04.1: a change of password that the application does not refuse is undone at once; without a way to undo it,
// it is not sent.
func TestEXP04_1_AcceptedPasswordIsUndone(t *testing.T) {
	site := passwordSite(true)
	res := explorePasswords(t, site, exploretest.NewResetter(site))
	assert.Equal(t, 3, undone(res), "none was refused")

	res = explorePasswords(t, passwordSite(true), nil)
	assert.Empty(t, probesOf(res.Report, "/perfil"))
}

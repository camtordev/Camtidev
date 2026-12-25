package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// hiddenLoginSite is a public site whose login no page links.
func hiddenLoginSite(path string) *exploretest.Site {
	site := exploretest.DemoSite()
	site.Pages[path] = site.Pages[site.LoginPath]
	delete(site.Pages, site.LoginPath)
	site.LoginPath, site.Home = path, "/inicio"
	site.Pages["/inicio"] = exploretest.SitePage{Public: true, Page: explore.Page{Title: "Inicio",
		Fingerprint: "fp:inicio", Elements: []explore.Element{exploretest.Link("Acerca de", "/acerca")}}}
	return site
}

// HU-EXP-01 (CA-EXP-01.1): the panel of a blog is at /admin/v1/login, which no page links. The declared routes that
// name a login are tried, the shortest first, and the second role goes straight to the one with the form.
func TestEXP01_1_LoginAtADeclaredRouteThatNoPageLinks(t *testing.T) {
	site := hiddenLoginSite("/admin/v1/login")
	in := demoInput()
	in.Routes = []string{"/admin/v1/login", "/admin/v1/logout", "/blog-info", "/user/signin", "/oauth/github/login"}

	res := explored(t, site, in)

	require.Len(t, res.Report.Logins, 2)
	for _, l := range res.Report.Logins {
		assert.True(t, l.OK, "%s: %s", l.Role, l.Error)
	}
	assert.Equal(t, explore.AccessAllowed, route(t, res.Report, "/admin/usuarios").Access["admin"])
}

// HU-EXP-01: only a few routes are tried, and a system without a login form says so as before.
func TestEXP01_1_FewDeclaredRoutesAreTriedAsTheLogin(t *testing.T) {
	site := hiddenLoginSite("/zzzzzzzzzz/very/deep/login")
	in := adminInput()
	in.Routes = []string{"/a/login", "/b/login", "/c/login", "/d/login", "/e/login", "/zzzzzzzzzz/very/deep/login"}

	res := explored(t, site, in)

	require.Len(t, res.Report.Logins, 1)
	assert.Contains(t, res.Report.Logins[0].Error, "no login form")
	assert.Equal(t, 1, site.Visits("/e/login"))
	assert.Zero(t, site.Visits("/zzzzzzzzzz/very/deep/login"))
}

// HU-EXP-01 (CA-EXP-01.1): a login that asks for the code of an image, or to drag a puzzle, cannot be passed. The
// report says it instead of "login rejected", which reads as wrong credentials; the credentials do not go to the code.
func TestEXP01_1_LoginWithACaptchaSaysSo(t *testing.T) {
	for name, c := range map[string]struct {
		field explore.Element
		text  string
		want  string
	}{
		"field by name": {field: exploretest.Input("Código", "verifyCode", "text", "form.login", true),
			want: `"verifyCode"`},
		"field by label": {field: exploretest.Input("验证码", "c", "text", "form.login", true), want: `"c"`},
		"puzzle":         {text: "请拖动滑块验证", want: "puzzle"},
	} {
		t.Run(name, func(t *testing.T) {
			site := exploretest.DemoSite()
			login := site.Pages[site.LoginPath]
			if c.field.Selector != "" {
				login.Page.Elements = append([]explore.Element{c.field}, login.Page.Elements...)
			}
			login.Page.Text = append(login.Page.Text, c.text)
			site.Pages[site.LoginPath] = login
			in := adminInput()
			in.Roles[0].Password = "never accepted"

			res := explored(t, site, in)

			require.Len(t, res.Report.Logins, 1)
			assert.False(t, res.Report.Logins[0].OK)
			assert.Contains(t, res.Report.Logins[0].Error, "captcha")
			assert.Contains(t, res.Report.Logins[0].Error, c.want)
			require.NotEmpty(t, site.Submissions())
			assert.Equal(t, "#f-email", site.Submissions()[0].Fills[0].Selector)
		})
	}
}

// HU-EXP-01: a rejected login without a captcha keeps its message, also with fields that only look like a code.
func TestEXP01_1_RejectedLoginWithoutCaptcha(t *testing.T) {
	site := exploretest.DemoSite()
	login := site.Pages[site.LoginPath]
	login.Page.Elements = append(login.Page.Elements,
		exploretest.Input("Código de país", "country_code", "text", "form.login", false))
	site.Pages[site.LoginPath] = login
	in := adminInput()
	in.Roles[0].Password = "wrong"

	res := explored(t, site, in)

	assert.Contains(t, res.Report.Logins[0].Error, "login rejected")
}

// HU-EXP-01 (CA-EXP-01.1): the panel of a public blog sends to its login who opens it, and no page names either
// (tech-blog).
func TestEXP01_1_LoginBehindTheEntryOfAPanel(t *testing.T) {
	site := hiddenLoginSite("/admin/entrar")
	site.Pages["/admin/"] = exploretest.SitePage{Page: site.Pages["/admin/usuarios"].Page}
	in := adminInput()
	in.Routes = []string{"/blog", "/admin/", "/administradores"}

	res := explored(t, site, in)

	require.Len(t, res.Report.Logins, 1)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
}

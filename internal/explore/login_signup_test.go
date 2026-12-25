package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// CA-EXP-01.1: a page called "sign in" that creates users is not the login when another link leads to it (E-Shop).
func TestEXP01_1_SignUpIsNotTheLogin(t *testing.T) {
	site := exploretest.DemoSite()
	site.Pages["/"] = exploretest.SitePage{Public: true, Page: explore.Page{Fingerprint: "fp:shop",
		Elements: []explore.Element{exploretest.Link("SIGN IN", "/signin.php"),
			exploretest.Link("LOG IN", site.LoginPath)}}}
	site.Pages["/signin.php"] = exploretest.SitePage{Public: true, Page: explore.Page{Fingerprint: "fp:signin",
		Elements: []explore.Element{exploretest.Input("First Name", "first_name", "text", "form.new", true),
			exploretest.Input("Last Name", "last_name", "text", "form.new", true),
			exploretest.Input("Mail", "email", "email", "form.new", true),
			exploretest.Input("Password", "password", "password", "form.new", true),
			exploretest.Button("Sign Me Up!", "form.new")}}}

	res, err := explore.New(explore.Deps{Browser: site}).Explore(context.Background(), adminInput())

	require.NoError(t, err)
	require.Len(t, res.Report.Logins, 1)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
	assert.False(t, res.Report.Logins[0].SignedUp)
}

package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EXP-01.1: a login that lands on a page with a server error opened the session: the role explores the rest and
// the page is reported with its error. Before, the profile of the Rails tutorial app, which failed with HTTP 500,
// ended the exploration of its role with "login rejected".
func TestEXP01_1_LoginSucceedsWhenTheLandingPageFails(t *testing.T) {
	site := formSite()
	panel := site.Pages["/panel"]
	panel.Page.Status = 500
	site.Pages["/panel"] = panel

	res := explored(t, site, adminInput())

	require.NotEmpty(t, res.Report.Logins)
	assert.True(t, res.Report.Logins[0].OK, res.Report.Logins[0].Error)
	assert.NotZero(t, site.Visits("/clientes"), "the rest of the system is explored")
}

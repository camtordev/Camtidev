package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// HU-EXP-01: the sandbox has no Internet, so a landing page that loads a CDN asset always has a failed request.
// It does not reject the login of the role (CA-EXP-01.1) and, since D-17, it does not mark the screen "with
// errors" either: the host is recorded apart as an external resource not available.
func TestEXP01_1_LoginSucceedsWhenAnExternalAssetFails(t *testing.T) {
	site := exploretest.DemoSite()
	panel := site.Pages[site.Landing]
	panel.Page.Requests = append(panel.Page.Requests, explore.Request{Method: "GET", Type: "Script",
		URL: "https://cdnjs.cloudflare.com/ajax/libs/moment.js/2.29.4/moment.min.js", Failed: true,
		Error: "net::ERR_PROXY_CONNECTION_FAILED"})
	panel.Page.Exceptions = []string{"ReferenceError: moment is not defined"}
	site.Pages[site.Landing] = panel

	res := explored(t, site, demoInput())

	require.NotEmpty(t, res.Report.Logins)
	for _, l := range res.Report.Logins {
		assert.True(t, l.OK, "%s: %s", l.Role, l.Error)
	}
	landing := route(t, res.Report, site.Landing)
	assert.Equal(t, explore.StatusFunctional, landing.Status, "D-17: an Internet asset is not an error of the system")
	assert.Equal(t, []string{"cdnjs.cloudflare.com"}, landing.External)
}

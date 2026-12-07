//go:build integration

package execution_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/explore/chrome"
	"github.com/camtordev/camtidev/internal/explore/chrome/chrometest"
)

// TestEJE08_2_NoCORSErrorsInTheBrowser covers T-EJE-08.2 on F-SPLIT (the spec names F-RS, whose Maven build runs
// only outside the cloud session): a real browser loads the SPA through the gateway, the SPA calls the API on its
// own origin, and the backend, which sends no CORS headers, answers it without blocked requests or script errors.
func TestEJE08_2_NoCORSErrorsInTheBrowser(t *testing.T) {
	eng := newEngine(t)
	p := project(t, executiontest.Fixture(t, "f-split"), "eje0802split")
	plan, sys := run(t, eng, p)
	t.Cleanup(func() { _ = eng.Stop(ctx(t), sys) })

	launchCtx, cancel := context.WithCancel(ctx(t))
	defer cancel()
	session, err := chrometest.Launcher(chrome.Options{}).Launch(launchCtx, explore.TargetOf(sys, plan.Recipe))
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close(context.Background()) })
	tab, err := session.Open(launchCtx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tab.Close(context.Background()) })

	page, err := tab.Visit(launchCtx, session.BaseURL())

	require.NoError(t, err)
	assert.Empty(t, page.Exceptions, "no uncaught script errors")
	var health *explore.Request
	for i, r := range page.Requests {
		assert.False(t, r.Failed, "request blocked or failed (CORS shows up here): %s %s: %s", r.Method, r.URL, r.Error)
		if strings.HasSuffix(r.URL, "/api/health") {
			health = &page.Requests[i]
		}
	}
	require.NotNil(t, health, "the SPA called the API: %+v", page.Requests)
	assert.Equal(t, 200, health.Status)
	shown := strings.Join(page.Text, " ")
	assert.True(t, strings.Contains(shown, "f-split-backend"), "the page shows the answer: %v", page.Text)
}

//go:build integration

package execution_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
)

var scriptSrc = regexp.MustCompile(`<script[^>]+src="([^"]+\.js)"`)

// TestEJE08_1_SPAReachesBackendThroughGateway covers T-EJE-08.1 and the compiled-value part of 08.2 on F-SPLIT,
// which builds without Maven (the spec names F-RS, whose Maven build runs only outside the cloud session): the
// frontend is compiled with the same origin and the gateway sends /api to a backend that sends no CORS headers.
func TestEJE08_1_SPAReachesBackendThroughGateway(t *testing.T) {
	eng := newEngine(t)
	p := project(t, executiontest.Fixture(t, "f-split"), "eje0801split")
	plan, sys := run(t, eng, p)
	t.Cleanup(func() { _ = eng.Stop(ctx(t), sys) })

	require.NotNil(t, plan.Recipe.Gateway, "a frontend with an API variable and a backend get a gateway")
	assert.Equal(t, "gateway", sys.Web)

	status, body := get(t, sys.URL+"/api/health")
	assert.Equal(t, 200, status)
	assert.True(t, strings.Contains(body, `"service":"f-split-backend"`),
		"the gateway sends /api to the backend: %q", body)

	status, page := get(t, sys.URL+"/")
	require.Equal(t, 200, status)
	m := scriptSrc.FindStringSubmatch(page)
	require.NotNil(t, m, page)
	status, bundle := get(t, sys.URL+m[1])
	require.Equal(t, 200, status)
	assert.False(t, strings.Contains(bundle, "UNSET"), "the build received the API variable: %s",
		around(bundle, "UNSET"))
	assert.False(t, strings.Contains(bundle, "localhost:3000"), "the compiled URL is not the developer's")
	assert.False(t, strings.Contains(bundle, "camtidev-same-origin"), "the marker is removed: %s",
		around(bundle, "camtidev-same-origin"))
	assert.True(t, strings.Contains(bundle, "/api/health"), "the bundle calls the API")
}

// around returns a short excerpt of s around the first match of sub, for failure messages.
func around(s, sub string) string {
	i := strings.Index(s, sub)
	if i < 0 {
		return ""
	}
	return s[max(0, i-60):min(len(s), i+60)]
}

// TestEJE08_3_HardcodedAPIURLIsReplaced covers T-EJE-08.3 on a variant of F-SPLIT (the spec names F-RS) with the
// backend URL written in the code and no build variable: the origin is replaced in the built files, the gateway
// serves the API on the same origin, and the replacement is a pending item for the review.
func TestEJE08_3_HardcodedAPIURLIsReplaced(t *testing.T) {
	src := executiontest.Fixture(t, "f-split")
	api := filepath.Join(src, "frontend", "src", "api.js")
	require.NoError(t, os.WriteFile(api, []byte("const API = 'http://localhost:3000';\n"+
		"export async function health() { return (await fetch(`${API}/api/health`)).json(); }\n"), 0o600))
	require.NoError(t, os.Remove(filepath.Join(src, "frontend", ".env.example")))
	eng := newEngine(t)
	p := project(t, src, "eje0803split")
	plan, sys := run(t, eng, p)
	t.Cleanup(func() { _ = eng.Stop(ctx(t), sys) })

	require.NotNil(t, plan.Recipe.Gateway)
	status, body := get(t, sys.URL+"/api/health")
	assert.Equal(t, 200, status)
	assert.True(t, strings.Contains(body, "f-split-backend"), body)
	_, page := get(t, sys.URL+"/")
	m := scriptSrc.FindStringSubmatch(page)
	require.NotNil(t, m, page)
	_, bundle := get(t, sys.URL+m[1])
	assert.False(t, strings.Contains(bundle, "localhost:3000"), "the hardcoded origin is replaced: %s",
		around(bundle, "localhost:3000"))

	data, err := os.ReadFile(filepath.Join(p.WorkDir, execution.PendingFile))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"hardcoded_api_url"`)
	assert.Contains(t, string(data), "http://localhost:3000")
}

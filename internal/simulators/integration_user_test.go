//go:build integration

package simulators_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// T-SIM-02.3 without an application: the login simulator, configured as in the sandbox, gives the known test user to
// who completes the login. Its rule looked at a parameter that the token request does not carry, so the user
// came empty.
func TestSIM02_3_TheLoginReturnsTheKnownUser(t *testing.T) {
	oidc := sandbox.OIDCSimulator()
	const name = "bunji-oidc-user-test"
	docker(t, "run", "-d", "--rm", "--name", name, "-p", "127.0.0.1::8080", "-e",
		"JSON_CONFIG="+oidc.Env["JSON_CONFIG"], oidc.Image)
	t.Cleanup(func() { docker(t, "rm", "-f", name) })
	base := "http://" + docker(t, "port", name, "8080") + "/default"
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	authorize := base + "/authorize?scope=openid&response_type=code&client_id=x&state=1" +
		"&redirect_uri=http%3A%2F%2Fa.test"
	var location string
	require.Eventually(t, func() bool {
		resp, err := client.Get(authorize)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		location = resp.Header.Get("Location")
		return resp.StatusCode == http.StatusFound
	}, 40*time.Second, 300*time.Millisecond)
	back, err := url.Parse(location)
	require.NoError(t, err)

	var token struct {
		Access string `json:"access_token"`
	}
	resp, err := client.PostForm(base+"/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {"x"},
		"client_secret": {"s"}, "code": {back.Query().Get("code")}, "redirect_uri": {"http://a.test"}})
	require.NoError(t, err)
	decode(t, resp, &token)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/userinfo", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token.Access)
	resp, err = client.Do(req)
	require.NoError(t, err)
	var user map[string]any
	decode(t, resp, &user)

	assert.Equal(t, sandbox.TestUserEmail, user["email"])
	for _, k := range []string{"sub", "name", "given_name", "family_name", "picture", "id", "login"} {
		assert.NotEmpty(t, user[k], k)
	}
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(data))
	require.NoError(t, json.Unmarshal(data, v))
}

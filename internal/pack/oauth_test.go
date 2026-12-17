package pack_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// TestREP09_PackageServesTheLoginSimulator: a system with the login simulator gives the replica the flag
// and the networks to serve it (HU-REP-09).
func TestREP09_PackageServesTheLoginSimulator(t *testing.T) {
	in := renderInput()
	in.System = []byte(strings.Replace(systemCompose, "networks:\n  sandbox:\n    internal: true",
		"  oidc:\n    image: mock-oauth2-server:2.3.0\n    networks:\n      sandbox: null\n"+
			"networks:\n  sandbox:\n    internal: true", 1))
	in.Images["oidc"] = "mock@sha256:" + hex64("e")
	in.OAuth = "http://oidc:8080"
	out, err := pack.Render(in)
	require.NoError(t, err)
	var doc renderedCompose
	require.NoError(t, yaml.Unmarshal(out, &doc), string(out))
	cmd, _ := doc.Services[pack.ReplicaService]["command"].([]any)
	assert.Contains(t, cmd, "--oauth-upstream")
	assert.Contains(t, cmd, "http://oidc:8080")
	assert.Contains(t, doc.Services[pack.ReplicaService]["networks"], "sandbox")

	plain, err := pack.Render(renderInput())
	require.NoError(t, err)
	assert.NotContains(t, string(plain), "--oauth-upstream", "a system without login simulator")
}

// TestREP09_OAuthFileListsTheLoginProviders: oauth.json has the real hosts of the providers of the
// catalog and where each route of the browser goes in the simulator.
func TestREP09_OAuthFileListsTheLoginProviders(t *testing.T) {
	data, err := pack.OAuthFile()
	require.NoError(t, err)
	var ps []replica.OAuthProvider
	require.NoError(t, json.Unmarshal(data, &ps))
	byID := map[string]replica.OAuthProvider{}
	for _, p := range ps {
		byID[p.ID] = p
	}
	require.Contains(t, byID, "google")
	require.Contains(t, byID, "microsoft")
	require.Contains(t, byID, "github")
	assert.NotContains(t, byID, "payments", "only the providers of the login simulator")
	assert.Contains(t, byID["google"].Hosts, "accounts.google.com")
	assert.Contains(t, byID["google"].Routes,
		replica.OAuthRoute{Method: "GET", Path: "/o/oauth2/v2/auth", To: "/default/authorize"})
}

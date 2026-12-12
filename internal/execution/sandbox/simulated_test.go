package sandbox_test

import (
	"crypto/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// T-SIM-02.1 and T-SIM-05.4 (U): the variables of the project that configure a login provider or an S3 endpoint
// point to the components of the sandbox; nothing is added to a project that does not declare them.
func TestSIM_SimulatedComponentsAreWiredThroughTheEnvironment(t *testing.T) {
	rc := recipe.Recipe{Services: []recipe.Service{sandbox.OIDCSimulator(), sandbox.S3Storage()}}
	example := []sandbox.Var{{Key: "OIDC_ISSUER", Value: "https://accounts.google.com"},
		{Key: "GOOGLE_CLIENT_ID", Value: "real-id"}, {Key: "GOOGLE_CLIENT_SECRET", Value: "real-secret"},
		{Key: "AWS_ENDPOINT", Value: "https://s3.amazonaws.com"}, {Key: "AWS_ACCESS_KEY_ID", Value: "AKIAREAL"},
		{Key: "AWS_BUCKET", Value: "prod-bucket"}, {Key: "UNRELATED", Value: "keep"}}

	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Example: example, Recipe: rc}, rand.Reader)

	require.NoError(t, err)
	assert.Equal(t, "http://oidc:8080/default", env.Vars["OIDC_ISSUER"])
	assert.Equal(t, "bunji-simulated", env.Vars["GOOGLE_CLIENT_ID"])
	assert.Equal(t, "bunji-simulated", env.Vars["GOOGLE_CLIENT_SECRET"])
	assert.Equal(t, "http://s3:9090", env.Vars["AWS_ENDPOINT"])
	assert.Equal(t, "bunji", env.Vars["AWS_ACCESS_KEY_ID"])
	assert.Equal(t, sandbox.S3Bucket, env.Vars["AWS_BUCKET"])
	assert.Equal(t, "keep", env.Vars["UNRELATED"])
	assert.NotContains(t, env.Vars, "AWS_URL")
	for k, v := range env.Vars {
		assert.False(t, strings.Contains(v, "real-") || strings.Contains(v, "AKIA"), k)
	}
}

func TestSIM_SimulatedServicesArePinnedByDigest(t *testing.T) {
	for _, s := range []recipe.Service{sandbox.OIDCSimulator(), sandbox.S3Storage()} {
		assert.Contains(t, s.Image, "@sha256:", s.Name)
		assert.Equal(t, recipe.KindOther, s.Kind)
	}
	assert.Contains(t, sandbox.OIDCSimulator().Env["JSON_CONFIG"], sandbox.TestUserEmail)
}

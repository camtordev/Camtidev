package replica_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// T-EMP-04.3: an invalid port fails the validation and the error names the field.
func TestEMP04_3_InvalidPortNamesTheField(t *testing.T) {
	_, err := replica.ParseConfig([]byte("version: 1\nport: abc\n"))
	require.ErrorIs(t, err, replica.ErrInvalidConfig)
	assert.Contains(t, err.Error(), "/port")
	for _, bad := range []string{"version: 1\nport: 70000\n", "version: 1\nidle_timeout: 3 days\n",
		"version: 1\nmax_sessions: 0\n", "version: 1\nagent: {questions_per_day: -1}\n"} {
		_, err := replica.ParseConfig([]byte(bad))
		assert.ErrorIs(t, err, replica.ErrInvalidConfig, bad)
	}
}

func TestDeployConfigDefaultsAndBasePath(t *testing.T) {
	cfg, err := replica.ParseConfig([]byte("version: 1\npublic_url: https://c.test/demo/\nmax_sessions: 2\n" +
		"idle_timeout: 30m\nagent: {questions_per_session: 20, questions_per_day: 200}\n"))
	require.NoError(t, err)
	assert.Equal(t, replica.DefaultPort, cfg.Port)
	assert.Equal(t, "/demo", cfg.BasePath())
	assert.Equal(t, 2, cfg.MaxSessions)
	assert.Equal(t, 200, cfg.Agent.QuestionsPerDay)
	cfg, err = replica.ParseConfig([]byte("version: 1\npublic_url: https://c.test\n"))
	require.NoError(t, err)
	assert.Empty(t, cfg.BasePath())
}

// The health path answers without a token, for the healthcheck of compose (HU-EMP-02).
func TestHealthWithoutToken(t *testing.T) {
	e := newEnv(t, envOptions{})
	resp := e.get(e.client(), replica.HealthPath)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, http.StatusForbidden, e.get(e.client(), "/").StatusCode)
}

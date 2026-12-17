package replica_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/replica"
)

// TestAGE02_WidgetReportsTheGuidePosition: the page tells the widget where to report the page of a
// guide, and the replica passes the position to the agent with the session of the link, never one the
// client sends (HU-AGE-02).
func TestAGE02_WidgetReportsTheGuidePosition(t *testing.T) {
	e := newEnv(t, envOptions{})
	c := e.session()
	cfg := pageConfig(t, body(t, e.get(c, "/customers")))
	assert.Equal(t, replica.StatePath, cfg["track"])

	resp, err := c.Post(e.server.URL+replica.StatePath, "application/json",
		strings.NewReader(`{"path":"/customers","index":1,"Session":"forged"}`))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var p agent.Progress
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&p))
	assert.Equal(t, agent.ProgressOnTrack, p.Status)
	assert.Equal(t, 1, p.Index)

	e.agent.mu.Lock()
	defer e.agent.mu.Unlock()
	require.Len(t, e.agent.positions, 1)
	pos := e.agent.positions[0]
	assert.Equal(t, "/customers", pos.Path)
	assert.NotEmpty(t, pos.Session)
	assert.NotEqual(t, "forged", pos.Session)

	bad, err := c.Post(e.server.URL+replica.StatePath, "application/json", strings.NewReader(`{`))
	require.NoError(t, err)
	_ = bad.Body.Close()
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode)

	anon, err := e.client().Post(e.server.URL+replica.StatePath, "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	_ = anon.Body.Close()
	assert.NotEqual(t, http.StatusOK, anon.StatusCode, "only clients with a link")
}

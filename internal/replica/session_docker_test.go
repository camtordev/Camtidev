package replica_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/replica"
)

type fakeCloner struct {
	mu      sync.Mutex
	cloned  []string
	dropped []string
}

func (c *fakeCloner) MakeTemplate(context.Context) error { return nil }

func (c *fakeCloner) Clone(_ context.Context, name string) (dbclone.Target, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cloned = append(c.cloned, name)
	return dbclone.Target{Database: name}, nil
}

func (c *fakeCloner) Drop(_ context.Context, name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropped = append(c.dropped, name)
	return nil
}

// fakeDocker answers the calls of DockerBackend and keeps the create request.
type fakeDocker struct {
	mu      sync.Mutex
	created replica.ContainerSpec
	calls   []string
}

func (d *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, r.Method+" "+strings.SplitN(r.URL.Path, "/", 3)[2])
	if strings.HasSuffix(r.URL.Path, "/containers/create") {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &d.created)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Id":"c1"}`))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TestREP02_DockerBackendMakesAHardenedContainerOnItsClone covers CA-REP-02.1 and CA-REP-11.2 without
// Docker: the session container gets its own clone in its environment, the hardening, the limits and the
// network; Destroy removes both.
func TestREP02_DockerBackendMakesAHardenedContainerOnItsClone(t *testing.T) {
	docker := &fakeDocker{}
	dsrv := httptest.NewServer(docker)
	t.Cleanup(dsrv.Close)
	app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(app.Close)
	appURL, err := url.Parse(app.URL)
	require.NoError(t, err)
	d, err := replica.NewDocker("tcp://" + strings.TrimPrefix(dsrv.URL, "http://"))
	require.NoError(t, err)
	cloner := &fakeCloner{}
	b := &replica.DockerBackend{Docker: d, Network: "bunji-demo_default", Cloner: cloner,
		Spec: replica.SessionSpec{Image: "sha256:web", Port: 8080, Env: map[string]string{
			"DB_DATABASE": "app", "DATABASE_URL": "postgresql://app:pw@db:5432/app?sslmode=disable",
			"APP_NAME": "app"},
			Database: &replica.SessionDB{Service: "db", Engine: "postgresql", Name: "app", User: "app"}},
		Address: func(context.Context, string) (string, error) { return appURL.Hostname(), nil }}
	b.Spec.Port, err = strconv.Atoi(appURL.Port())
	require.NoError(t, err)
	key := replica.SessionPrefix + "0011223344556677g1"
	upstream, err := b.Prepare(context.Background(), key)
	require.NoError(t, err)
	assert.Equal(t, app.URL, upstream)
	require.Equal(t, []string{"s_0011223344556677g1"}, cloner.cloned)
	c := docker.created
	assert.Contains(t, c.Env, "DB_DATABASE=s_0011223344556677g1")
	assert.Contains(t, c.Env, "DATABASE_URL=postgresql://app:pw@db:5432/s_0011223344556677g1?sslmode=disable")
	assert.Contains(t, c.Env, "APP_NAME=app", "a variable that is not about the database keeps its value")
	h := c.HostConfig
	assert.False(t, h.Privileged)
	assert.Equal(t, []string{"ALL"}, h.CapDrop)
	assert.True(t, slices.Contains(h.SecurityOpt, "no-new-privileges"))
	assert.Equal(t, "bunji-demo_default", h.NetworkMode)
	assert.EqualValues(t, replica.DefaultSessionMemory, h.Memory)
	require.NotNil(t, h.PidsLimit)
	assert.Empty(t, h.Binds)
	require.NoError(t, b.Destroy(context.Background(), key))
	assert.Equal(t, []string{"s_0011223344556677g1"}, cloner.dropped)
	assert.Contains(t, docker.calls, "DELETE containers/"+key)
}

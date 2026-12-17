package replica_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

const guardImage = "sha256:0123"

// newGuard returns a guard in front of a fake Docker that counts the calls that got through and keeps
// the last body.
func newGuard(t *testing.T) (*httptest.Server, *atomic.Int32, *atomic.Value) {
	t.Helper()
	var passed atomic.Int32
	var last atomic.Value
	docker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		passed.Add(1)
		b, _ := io.ReadAll(r.Body)
		last.Store(string(b))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Id":"abc"}`))
	}))
	t.Cleanup(docker.Close)
	up, err := url.Parse(docker.URL)
	require.NoError(t, err)
	guard, err := replica.NewDockerGuard(replica.GuardConfig{Upstream: up, Images: []string{guardImage},
		ExecPrefix: "bunji-demo-db-", Network: "bunji-demo_default"})
	require.NoError(t, err)
	srv := httptest.NewServer(guard)
	t.Cleanup(srv.Close)
	return srv, &passed, &last
}

func hardened() replica.ContainerSpec {
	pids := int64(512)
	return replica.ContainerSpec{Image: guardImage, HostConfig: replica.HostConfig{
		CapDrop: []string{"ALL"}, CapAdd: []string{"CHOWN"}, SecurityOpt: []string{"no-new-privileges"},
		NetworkMode: "bunji-demo_default", Memory: 512 << 20, NanoCPUs: 1e9, PidsLimit: &pids}}
}

func create(t *testing.T, srv *httptest.Server, name string, body []byte) int {
	t.Helper()
	resp, err := http.Post(srv.URL+"/v1.44/containers/create?name="+name, "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// TestREP11_1_GuardRefusesCallsOutsideTheList covers CA-REP-11.1 at the guard.
func TestREP11_1_GuardRefusesCallsOutsideTheList(t *testing.T) {
	srv, passed, _ := newGuard(t)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/v1.44/images/json"},
		{http.MethodPost, "/v1.44/containers/bunji-demo-web-1/stop"},
		{http.MethodDelete, "/v1.44/containers/bunji-demo-db-1"},
		{http.MethodPost, "/v1.44/containers/bunji-s-abc/exec"},
		{http.MethodPost, "/v1.44/build"},
		{http.MethodPut, "/v1.44/containers/bunji-s-abc/archive"},
	} {
		req, err := http.NewRequest(c.method, srv.URL+c.path, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%s %s", c.method, c.path)
	}
	assert.Zero(t, passed.Load())
	for _, path := range []string{"/v1.44/_ping", "/v1.44/containers/bunji-s-abc/json"} {
		resp, err := http.Get(srv.URL + path)
		require.NoError(t, err)
		_ = resp.Body.Close()
	}
	resp, err := http.Post(srv.URL+"/v1.44/containers/bunji-demo-db-1/exec", "application/json", nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.EqualValues(t, 3, passed.Load())
}

// TestREP11_2_GuardRefusesUnsafeContainers covers CA-REP-11.2 at the guard.
func TestREP11_2_GuardRefusesUnsafeContainers(t *testing.T) {
	srv, passed, _ := newGuard(t)
	cases := map[string]func(*replica.ContainerSpec){
		"privileged":    func(s *replica.ContainerSpec) { s.HostConfig.Privileged = true },
		"bind root":     func(s *replica.ContainerSpec) { s.HostConfig.Binds = []string{"/:/host"} },
		"host network":  func(s *replica.ContainerSpec) { s.HostConfig.NetworkMode = "host" },
		"other network": func(s *replica.ContainerSpec) { s.HostConfig.NetworkMode = "bridge" },
		"host pid":      func(s *replica.ContainerSpec) { s.HostConfig.PidMode = "host" },
		"keeps caps":    func(s *replica.ContainerSpec) { s.HostConfig.CapDrop = nil },
		"sys admin":     func(s *replica.ContainerSpec) { s.HostConfig.CapAdd = []string{"SYS_ADMIN"} },
		"unconfined": func(s *replica.ContainerSpec) {
			s.HostConfig.SecurityOpt = append(s.HostConfig.SecurityOpt, "seccomp=unconfined")
		},
		"no limits":   func(s *replica.ContainerSpec) { s.HostConfig.Memory = 0 },
		"other image": func(s *replica.ContainerSpec) { s.Image = "alpine" },
		"bind mount": func(s *replica.ContainerSpec) {
			s.HostConfig.Mounts = []replica.Mount{{Type: "bind", Source: "/var/run/docker.sock", Target: "/s"}}
		},
	}
	for name, change := range cases {
		spec := hardened()
		change(&spec)
		body, err := json.Marshal(spec)
		require.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, create(t, srv, "bunji-s-abc", body), name)
	}
	body, err := json.Marshal(hardened())
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, create(t, srv, "evil", body), "name outside the prefix")
	assert.Zero(t, passed.Load())
	assert.Equal(t, http.StatusCreated, create(t, srv, "bunji-s-abc", body))
}

// TestREP11_2_GuardDropsUnknownFields checks that a field the guard does not check never reaches Docker.
func TestREP11_2_GuardDropsUnknownFields(t *testing.T) {
	srv, _, last := newGuard(t)
	var raw map[string]any
	b, err := json.Marshal(hardened())
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, &raw))
	raw["HostConfig"].(map[string]any)["VolumesFrom"] = []string{"bunji-demo-db-1"}
	raw["HostConfig"].(map[string]any)["CgroupnsMode"] = "host"
	b, err = json.Marshal(raw)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, create(t, srv, "bunji-s-abc", b))
	sent, _ := last.Load().(string)
	assert.NotContains(t, sent, "VolumesFrom")
	assert.NotContains(t, sent, "CgroupnsMode")
	assert.True(t, strings.Contains(sent, `"CapDrop":["ALL"]`), sent)
}

// TestREP11_WollomaticFlagsMatchTheGuard checks the flags of the socket proxy carry the same list.
func TestREP11_WollomaticFlagsMatchTheGuard(t *testing.T) {
	flags := replica.WollomaticFlags("bunji-demo-db-")
	require.Len(t, flags, 4)
	assert.True(t, strings.HasPrefix(flags[0], "-allowGET=^/v1"))
	assert.Contains(t, strings.Join(flags, " "), "bunji-demo-db-")
}

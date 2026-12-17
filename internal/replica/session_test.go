package replica_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/replica"
)

// fakeBackend serves each session with its own test server that answers with the session key and the
// app cookie it received, so tests see which application a request reached.
type fakeBackend struct {
	t         *testing.T
	mu        sync.Mutex
	prepared  []string
	destroyed []string
	gate      chan struct{}
}

func (b *fakeBackend) Prepare(_ context.Context, key string) (string, error) {
	if b.gate != nil {
		<-b.gate
	}
	b.mu.Lock()
	b.prepared = append(b.prepared, key)
	b.mu.Unlock()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/html" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, "<html><head></head><body><h1>App</h1></body></html>")
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		c, _ := r.Cookie("app")
		v := ""
		if c != nil {
			v = c.Value
		}
		_, _ = fmt.Fprintf(w, "%s|%s", key, v)
	}))
	b.t.Cleanup(srv.Close)
	return srv.URL, nil
}

func (b *fakeBackend) Destroy(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.destroyed = append(b.destroyed, key)
	return nil
}

func (b *fakeBackend) counts() (int, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.prepared), len(b.destroyed)
}

// roleAuth logs in by returning the cookie app=<role login>.
type roleAuth struct{}

func (roleAuth) Login(_ context.Context, _ string, role replica.RoleLogin) ([]*http.Cookie, error) {
	return []*http.Cookie{{Name: "app", Value: role.Login}}, nil
}

// movingClock is a clock the test moves.
type movingClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *movingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *movingClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type sessionEnv struct {
	*env
	mgr     *replica.Manager
	backend *fakeBackend
	mclock  *movingClock
}

var testRoles = []replica.RoleLogin{{Name: "admin", Login: "admin@demo.test", Password: "x"},
	{Name: "cliente", Login: "cliente@demo.test", Password: "y"}}

func newSessionEnv(t *testing.T, cfg replica.ManagerConfig, gate chan struct{}) *sessionEnv {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	clock := &movingClock{t: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)}
	acc, err := replica.OpenAccess(ctx, filepath.Join(t.TempDir(), "replica.db"), clock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = acc.Close() })
	backend := &fakeBackend{t: t, gate: gate}
	if cfg.Roles == nil {
		cfg.Roles = testRoles
	}
	mgr, err := replica.NewManager(cfg, backend, roleAuth{}, acc, clock, nil)
	require.NoError(t, err)
	go func() { _ = mgr.Run(ctx, time.Hour) }()
	catalog, err := i18n.New(replica.Locales())
	require.NoError(t, err)
	stub := &stubAgent{events: []agent.Event{{Type: agent.EventAnswer,
		Answer: &agent.Answer{Kind: agent.KindUnknown, Text: "no"}}}}
	srv, err := replica.New(ctx, replica.Options{Config: replica.Config{Version: 1}, Model: modeltest.FLAR(t)},
		replica.Deps{Agent: stub, Access: acc, Translator: catalog, Clock: &fixedClock{t: clock.Now()},
			Sessions: mgr})
	require.NoError(t, err)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	e := &env{t: t, access: acc, agent: stub, server: ts}
	return &sessionEnv{env: e, mgr: mgr, backend: backend, mclock: clock}
}

// open enters with a new token and returns the client.
func (e *sessionEnv) open() *http.Client {
	c := e.client()
	_, secret := e.token("cliente")
	require.Equal(e.t, http.StatusSeeOther, e.enter(c, secret))
	return c
}

func (e *sessionEnv) status(c *http.Client) map[string]any {
	resp := e.get(c, replica.SessionStatusPath)
	var st map[string]any
	require.NoError(e.t, json.NewDecoder(resp.Body).Decode(&st))
	return st
}

// waitState polls the status of c until it is state.
func (e *sessionEnv) waitState(c *http.Client, state string) map[string]any {
	var st map[string]any
	require.Eventually(e.t, func() bool {
		st = e.status(c)
		return st["state"] == state
	}, 5*time.Second, 10*time.Millisecond)
	return st
}

func (e *sessionEnv) page(c *http.Client, path string) (int, string) {
	req, err := http.NewRequest(http.MethodGet, e.server.URL+path, nil)
	require.NoError(e.t, err)
	req.Header.Set("Accept", "text/html")
	resp, err := c.Do(req)
	require.NoError(e.t, err)
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	require.NoError(e.t, err)
	return resp.StatusCode, string(b)
}

// TestREP01_LoadingPageThenOwnApplication covers CA-REP-01.1 and CA-REP-01.2 with a fake backend: while the
// session is prepared the client sees the loading page; once ready, its requests reach its own application,
// logged in with the default role.
func TestREP01_LoadingPageThenOwnApplication(t *testing.T) {
	gate := make(chan struct{})
	e := newSessionEnv(t, replica.ManagerConfig{}, gate)
	c := e.open()
	status, body := e.page(c, "/")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `data-state="preparing"`)
	assert.Contains(t, body, "Preparando tu sesión")
	assert.Contains(t, body, replica.SessionScriptPath)
	close(gate)
	e.waitState(c, "ready")
	_, body = e.page(c, "/")
	assert.True(t, strings.HasPrefix(body, replica.SessionPrefix), body)
	assert.True(t, strings.HasSuffix(body, "|admin@demo.test"), "default role logged in: %s", body)
}

// TestREP01_3_PreparationTimesRecorded covers CA-REP-01.3 with a fake backend: 10 sessions, 10 times.
func TestREP01_3_PreparationTimesRecorded(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{}, nil)
	clients := make([]*http.Client, 10)
	for i := range clients {
		clients[i] = e.open()
		e.status(clients[i])
	}
	for _, c := range clients {
		e.waitState(c, "ready")
	}
	times, err := e.access.PrepareTimes(context.Background())
	require.NoError(t, err)
	assert.Len(t, times, 10)
}

// TestREP02_SessionsReachTheirOwnApplication covers CA-REP-02.1 and 02.2 at the proxy: two clients never
// reach the same application.
func TestREP02_SessionsReachTheirOwnApplication(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{}, nil)
	a, b := e.open(), e.open()
	e.status(a)
	e.status(b)
	e.waitState(a, "ready")
	e.waitState(b, "ready")
	_, bodyA := e.page(a, "/")
	_, bodyB := e.page(b, "/")
	keyA, _, _ := strings.Cut(bodyA, "|")
	keyB, _, _ := strings.Cut(bodyB, "|")
	assert.NotEqual(t, keyA, keyB)
}

// TestREP03_ResetGivesANewSession covers CA-REP-03.1 at the manager: the old resources are destroyed and a
// new session is prepared from the template.
func TestREP03_ResetGivesANewSession(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{}, nil)
	c := e.open()
	e.status(c)
	e.waitState(c, "ready")
	_, before := e.page(c, "/")
	resp, err := c.Post(e.server.URL+replica.SessionResetPath, "application/json", nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	e.waitState(c, "ready")
	_, after := e.page(c, "/")
	oldKey, _, _ := strings.Cut(before, "|")
	newKey, _, _ := strings.Cut(after, "|")
	assert.NotEqual(t, oldKey, newKey)
	_, destroyed := e.backend.counts()
	assert.Equal(t, 1, destroyed)
}

// TestREP04_RolesAndRoleChange covers CA-REP-04.1 and 04.2 at the replica: both roles are listed and the
// change logs the chosen test user in.
func TestREP04_RolesAndRoleChange(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{}, nil)
	c := e.open()
	e.status(c)
	e.waitState(c, "ready")
	resp := e.get(c, replica.RolesPath)
	var roles struct {
		Roles []string `json:"roles"`
		Role  string   `json:"role"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&roles))
	assert.Equal(t, []string{"admin", "cliente"}, roles.Roles)
	assert.Equal(t, "admin", roles.Role)
	post, err := c.Post(e.server.URL+replica.SessionRolePath, "application/json",
		strings.NewReader(`{"role":"cliente"}`))
	require.NoError(t, err)
	_ = post.Body.Close()
	require.Equal(t, http.StatusOK, post.StatusCode)
	_, body := e.page(c, "/")
	assert.True(t, strings.HasSuffix(body, "|cliente@demo.test"), body)
	bad, err := c.Post(e.server.URL+replica.SessionRolePath, "application/json", strings.NewReader(`{"role":"root"}`))
	require.NoError(t, err)
	_ = bad.Body.Close()
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode)
}

// TestREP05_1_QueueWhenFull covers CA-REP-05.1: with a maximum of 1 the second client waits with its
// place in line and gets in when the first session closes.
func TestREP05_1_QueueWhenFull(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{MaxSessions: 1}, nil)
	first, second := e.open(), e.open()
	e.status(first)
	e.waitState(first, "ready")
	st := e.status(second)
	assert.Equal(t, "waiting", st["state"])
	assert.EqualValues(t, 1, st["position"])
	_, body := e.page(second, "/")
	assert.Contains(t, body, "número 1 en la fila")
	resp, err := first.Post(e.server.URL+replica.SessionResetPath, "application/json", nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "waiting", e.status(first)["state"], "the reset of the first queues it behind the second")
	e.waitState(second, "ready")
}

// TestREP05_2_WaitingClientsDoNotTouchActiveSessions covers CA-REP-05.2 at the manager: with a maximum of
// 2, 10 attempts prepare only 2 sessions and the active ones keep answering.
func TestREP05_2_WaitingClientsDoNotTouchActiveSessions(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{MaxSessions: 2}, nil)
	active := []*http.Client{e.open(), e.open()}
	for _, c := range active {
		e.status(c)
		e.waitState(c, "ready")
	}
	for range 8 {
		assert.Equal(t, "waiting", e.status(e.open())["state"])
	}
	for _, c := range active {
		start := time.Now()
		status, _ := e.page(c, "/")
		assert.Equal(t, http.StatusOK, status)
		assert.Less(t, time.Since(start), time.Second)
	}
	prepared, _ := e.backend.counts()
	assert.Equal(t, 2, prepared)
}

// TestREP06_IdleSessionsCloseAndTheClientIsTold covers CA-REP-06.1, 06.2 and 06.3 with a controllable
// clock: the session survives 9 minutes 59 seconds idle, closes at 10 minutes, its resources are removed
// and the client gets a new session with the notice.
func TestREP06_IdleSessionsCloseAndTheClientIsTold(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{IdleTimeout: 10 * time.Minute}, nil)
	c := e.open()
	e.status(c)
	e.waitState(c, "ready")
	e.mclock.add(10*time.Minute - time.Second)
	e.mgr.Reap(context.Background())
	_, destroyed := e.backend.counts()
	assert.Equal(t, 0, destroyed)
	e.mclock.add(time.Second)
	e.mgr.Reap(context.Background())
	_, destroyed = e.backend.counts()
	assert.Equal(t, 1, destroyed)
	_, body := e.page(c, "/")
	assert.Contains(t, body, "Tu sesión se reinició por inactividad")
	st := e.waitState(c, "ready")
	assert.NotEmpty(t, st["notice"])
}

// TestREP10_2_RevokedTokenClosesItsSessions covers the closing part of CA-REP-10.2 with sessions.
func TestREP10_2_RevokedTokenClosesItsSessions(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{}, nil)
	c := e.client()
	tok, secret := e.token("cliente")
	e.enter(c, secret)
	e.status(c)
	e.waitState(c, "ready")
	_, err := e.access.RevokeToken(context.Background(), tok.ID)
	require.NoError(t, err)
	e.mgr.Reap(context.Background())
	_, destroyed := e.backend.counts()
	assert.Equal(t, 1, destroyed)
}

// TestREP03_WidgetGetsTheSessionControls checks that the pages of a session carry the paths of the reset
// button and the role selector of the widget.
func TestREP03_WidgetGetsTheSessionControls(t *testing.T) {
	e := newSessionEnv(t, replica.ManagerConfig{}, nil)
	c := e.open()
	e.status(c)
	e.waitState(c, "ready")
	_, body := e.page(c, "/html")
	assert.Contains(t, body, `"reset":"`+replica.SessionResetPath+`"`)
	assert.Contains(t, body, `"roles":"`+replica.RolesPath+`"`)
	assert.Contains(t, body, "Reiniciar la demostración")
}

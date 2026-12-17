package replica_test

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/replica"
)

// fixedClock never moves, so the rate limiter refills nothing during a test.
type fixedClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// stubAgent answers every question with the same events and keeps every guide on track.
type stubAgent struct {
	mu        sync.Mutex
	events    []agent.Event
	asked     []agent.Question
	positions []agent.Position
}

func (a *stubAgent) Track(p agent.Position) agent.Progress {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.positions = append(a.positions, p)
	return agent.Progress{Status: agent.ProgressOnTrack, Index: p.Index}
}

// questions returns a copy of the questions asked so far, safe to read while handlers still run.
func (a *stubAgent) questions() []agent.Question {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]agent.Question(nil), a.asked...)
}

func (a *stubAgent) Ask(_ context.Context, q agent.Question, emit agent.Emit) error {
	a.mu.Lock()
	a.asked = append(a.asked, q)
	a.mu.Unlock()
	for _, e := range a.events {
		emit(e)
	}
	return nil
}

// env is a replica in front of an upstream, with its state database.
type env struct {
	t        *testing.T
	access   *replica.Access
	clock    *fixedClock
	agent    *stubAgent
	server   *httptest.Server
	upstream *httptest.Server
}

type envOptions struct {
	cfg      replica.Config
	password string
	model    *model.Model
	blocked  []model.BlockedRoute
	upstream http.Handler
	oauth    *replica.OAuth
}

func newEnv(t *testing.T, o envOptions) *env {
	t.Helper()
	ctx := context.Background()
	clock := &fixedClock{t: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)}
	acc, err := replica.OpenAccess(ctx, filepath.Join(t.TempDir(), "replica.db"), clock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = acc.Close() })
	if o.upstream == nil {
		o.upstream = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><html><head><title>App</title></head><body>App</body></html>"))
		})
	}
	up := httptest.NewServer(o.upstream)
	t.Cleanup(up.Close)
	if o.model == nil {
		o.model = modeltest.FLAR(t)
	}
	if o.cfg.Version == 0 {
		o.cfg.Version = 1
	}
	catalog, err := i18n.New(replica.Locales())
	require.NoError(t, err)
	answer := &agent.Answer{Kind: agent.KindUnknown, Text: "no"}
	stub := &stubAgent{events: []agent.Event{{Type: agent.EventAnswer, Answer: answer}}}
	upURL, _ := url.Parse(up.URL)
	srv, err := replica.New(ctx, replica.Options{Upstream: upURL, Config: o.cfg, Model: o.model, Blocked: o.blocked,
		Password: o.password, OAuth: o.oauth},
		replica.Deps{Agent: stub, Access: acc, Translator: catalog, Clock: clock})
	require.NoError(t, err)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &env{t: t, access: acc, clock: clock, agent: stub, server: ts, upstream: up}
}

// client returns an HTTP client with a cookie jar that does not follow redirects.
func (e *env) client() *http.Client {
	jar, err := cookiejar.New(nil)
	require.NoError(e.t, err)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

// token creates a token and returns its secret.
func (e *env) token(name string) (replica.Token, string) {
	tok, secret, err := e.access.CreateToken(context.Background(), name)
	require.NoError(e.t, err)
	return tok, secret
}

// enter opens the link of a token with c and returns the status.
func (e *env) enter(c *http.Client, secret string) int {
	resp, err := c.Get(e.server.URL + replica.EnterPath + "?token=" + url.QueryEscape(secret))
	require.NoError(e.t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

func (e *env) get(c *http.Client, path string) *http.Response {
	resp, err := c.Get(e.server.URL + path)
	require.NoError(e.t, err)
	e.t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

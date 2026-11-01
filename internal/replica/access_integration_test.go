//go:build integration

package replica_test

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/replica"
)

func TestREP10_1_NoTokenOrFakeTokenIs403(t *testing.T) {
	e := newEnv(t, envOptions{})
	c := e.client()
	assert.Equal(t, http.StatusForbidden, e.get(c, "/").StatusCode, "without token")
	assert.Equal(t, http.StatusForbidden, e.enter(c, ""), "empty token")
	assert.Equal(t, http.StatusForbidden, e.enter(c, "not-a-real-token"), "fake token")
	assert.Equal(t, http.StatusForbidden, e.get(c, replica.WidgetJSPath).StatusCode, "widget also guarded")
	assert.Equal(t, 0, e.sessions(""), "no session created")

	req, err := http.NewRequest(http.MethodGet, e.server.URL+"/", nil)
	require.NoError(t, err)
	req.AddCookie(&http.Cookie{Name: replica.CookieName, Value: "forged.signature"})
	resp, err := c.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "forged cookie")
}

func TestREP10_TokenIsExchangedForCookie(t *testing.T) {
	e := newEnv(t, envOptions{})
	tok, secret := e.token("cliente-a")
	c := e.client()
	resp, err := c.Get(e.server.URL + replica.EnterPath + "?token=" + secret + "&next=/clientes")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "/clientes", resp.Header.Get("Location"))
	var cookie *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == replica.CookieName {
			cookie = ck
		}
	}
	require.NotNil(t, cookie)
	assert.True(t, cookie.HttpOnly)
	assert.NotContains(t, cookie.Value, secret, "the cookie never carries the token")
	assert.Equal(t, 1, e.sessions(tok.ID))
	assert.Equal(t, http.StatusOK, e.get(c, "/").StatusCode)

	resp, err = c.Get(e.server.URL + replica.EnterPath + "?token=" + secret + "&next=//evil.example/")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "/", resp.Header.Get("Location"), "no open redirect")
}

func TestREP10_2_RevokedTokenIs403AndClosesSessions(t *testing.T) {
	e := newEnv(t, envOptions{})
	tok, secret := e.token("cliente-a")
	c := e.client()
	require.Equal(t, http.StatusSeeOther, e.enter(c, secret))
	require.Equal(t, http.StatusOK, e.get(c, "/").StatusCode)
	other, otherSecret := e.token("cliente-b")
	c2 := e.client()
	require.Equal(t, http.StatusSeeOther, e.enter(c2, otherSecret))

	closed, err := e.access.RevokeToken(context.Background(), tok.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, closed)
	assert.Equal(t, 0, e.sessions(tok.ID), "session closed")
	resp := e.get(c, "/")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "next request")
	body, _ := io.ReadAll(resp.Body)
	assert.Contains(t, string(body), "revocado")
	assert.Equal(t, http.StatusForbidden, e.enter(e.client(), secret), "the link no longer works")
	assert.Equal(t, http.StatusOK, e.get(c2, "/").StatusCode, "other tokens keep working")
	assert.Equal(t, 1, e.sessions(other.ID))
	_, err = e.access.RevokeToken(context.Background(), "tok_missing")
	require.ErrorIs(t, err, replica.ErrInvalidToken)
}

func TestREP10_3_RateLimitPerToken(t *testing.T) {
	e := newEnv(t, envOptions{cfg: replica.Config{Access: replica.AccessCfg{RequestsPerMinute: 10}}})
	_, secret := e.token("cliente-a")
	c := e.client()
	codes := map[int]int{}
	codes[e.enter(c, secret)]++
	for range 14 {
		codes[e.get(c, "/").StatusCode]++
	}
	assert.Equal(t, 5, codes[http.StatusTooManyRequests], "%v", codes)
	assert.Equal(t, 9, codes[http.StatusOK], "%v", codes)
	assert.Equal(t, 1, codes[http.StatusSeeOther], "%v", codes)

	_, other := e.token("cliente-b")
	c2 := e.client()
	assert.Equal(t, http.StatusSeeOther, e.enter(c2, other))
	assert.Equal(t, http.StatusOK, e.get(c2, "/").StatusCode, "the limit is per token")

	e.clock.advance(6 * time.Second)
	assert.Equal(t, http.StatusOK, e.get(c, "/").StatusCode, "one request refilled after 6 s")
}

func TestREP10_4_BasicAuth(t *testing.T) {
	cfg := replica.Config{Access: replica.AccessCfg{BasicAuth: &replica.BasicAuthCfg{User: "demo",
		PasswordEnv: "CAMTIDEV_REPLICA_PASSWORD"}}}
	e := newEnv(t, envOptions{cfg: cfg, password: "s3cret"})
	_, secret := e.token("cliente-a")
	c := e.client()
	assert.Equal(t, http.StatusUnauthorized, e.enter(c, secret), "without credentials")
	assert.Equal(t, 0, e.sessions(""))

	resp := e.get(c, "/")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("WWW-Authenticate"), "Basic")

	do := func(path, user, pass string) *http.Response {
		req, err := http.NewRequest(http.MethodGet, e.server.URL+path, nil)
		require.NoError(t, err)
		req.SetBasicAuth(user, pass)
		r, err := c.Do(req)
		require.NoError(t, err)
		_ = r.Body.Close()
		return r
	}
	assert.Equal(t, http.StatusUnauthorized, do(replica.EnterPath+"?token="+secret, "demo", "bad").StatusCode)
	assert.Equal(t, http.StatusSeeOther, do(replica.EnterPath+"?token="+secret, "demo", "s3cret").StatusCode)
	assert.Equal(t, http.StatusOK, do("/", "demo", "s3cret").StatusCode, "access with credentials and token")
	assert.Equal(t, http.StatusUnauthorized, e.get(c, "/").StatusCode, "the cookie alone is not enough")
}

func TestREP10_BasicAuthNeedsPassword(t *testing.T) {
	cfg := replica.Config{Version: 1, Access: replica.AccessCfg{BasicAuth: &replica.BasicAuthCfg{User: "demo",
		PasswordEnv: "CAMTIDEV_REPLICA_PASSWORD"}}}
	_, err := replica.New(context.Background(), replica.Options{Config: cfg}, replica.Deps{})
	require.ErrorIs(t, err, replica.ErrInvalidOptions)
}

func (c *fixedClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func (e *env) sessions(token string) int {
	n, err := e.access.OpenSessions(context.Background(), token)
	require.NoError(e.t, err)
	return n
}

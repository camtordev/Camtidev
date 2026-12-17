package replica

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Paths of the access flow.
const (
	// EnterPath exchanges the token of a link (?token=...) for the session cookie.
	EnterPath = PathPrefix + "enter"
	// CookieName is the name of the signed session cookie.
	CookieName = "bunji_session"
)

// sessionKey carries the access session of a request in its context.
type sessionKey struct{}

// sessionOf returns the access session the guard checked for r.
func sessionOf(r *http.Request) (Session, bool) {
	s, ok := r.Context().Value(sessionKey{}).(Session)
	return s, ok
}

// guard protects every path of the replica: optional basic authentication (401), a valid session
// of a valid token (403) and a rate limit per token (429).
type guard struct {
	access   *Access
	key      []byte
	cfg      AccessCfg
	password string
	clock    Clock
	pages    pages

	mu       sync.Mutex
	limiters map[string]*rate.Limiter
}

func (g *guard) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.basicOK(r) {
			w.Header().Set("WWW-Authenticate", `Basic realm="bunji", charset="UTF-8"`)
			g.pages.error(w, r, http.StatusUnauthorized, "replica.access.auth_required")
			return
		}
		if r.URL.Path == EnterPath {
			g.enter(w, r)
			return
		}
		s, err := g.session(r)
		if err != nil {
			key := "replica.access.forbidden"
			if errors.Is(err, ErrRevoked) {
				key = "replica.access.revoked"
			}
			g.pages.error(w, r, http.StatusForbidden, key)
			return
		}
		if !g.allow(s.Token) {
			g.pages.error(w, r, http.StatusTooManyRequests, "replica.access.rate_limited")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, s)))
	})
}

// enter exchanges the token of the link for a session cookie and redirects to the next path.
func (g *guard) enter(w http.ResponseWriter, r *http.Request) {
	s, err := g.access.Exchange(r.Context(), r.URL.Query().Get("token"))
	if err != nil {
		key := "replica.access.forbidden"
		if errors.Is(err, ErrRevoked) {
			key = "replica.access.revoked"
		}
		g.pages.error(w, r, http.StatusForbidden, key)
		return
	}
	if !g.allow(s.Token) {
		g.pages.error(w, r, http.StatusTooManyRequests, "replica.access.rate_limited")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: g.sign(s.ID), Path: "/", HttpOnly: true,
		Secure: g.cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
}

// session returns the session of the signed cookie of r.
func (g *guard) session(r *http.Request) (Session, error) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return Session{}, ErrNoSession
	}
	id, ok := g.verify(c.Value)
	if !ok {
		return Session{}, ErrNoSession
	}
	return g.access.Check(r.Context(), id)
}

// allow applies the rate limit of a token, measured on the injected clock (CA-REP-10.3).
func (g *guard) allow(token string) bool {
	g.mu.Lock()
	l, ok := g.limiters[token]
	if !ok {
		every := time.Minute / time.Duration(g.cfg.RequestsPerMinute)
		l = rate.NewLimiter(rate.Every(every), g.cfg.Burst)
		g.limiters[token] = l
	}
	g.mu.Unlock()
	return l.AllowN(g.clock.Now(), 1)
}

// basicOK checks the basic authentication when it is configured (CA-REP-10.4).
func (g *guard) basicOK(r *http.Request) bool {
	if g.cfg.BasicAuth == nil {
		return true
	}
	user, pass, ok := r.BasicAuth()
	if !ok || g.password == "" {
		return false
	}
	u := subtle.ConstantTimeCompare([]byte(user), []byte(g.cfg.BasicAuth.User))
	p := subtle.ConstantTimeCompare([]byte(pass), []byte(g.password))
	return u&p == 1
}

func (g *guard) sign(id string) string {
	return id + "." + g.mac(id)
}

func (g *guard) verify(value string) (string, bool) {
	id, sig, ok := strings.Cut(value, ".")
	if !ok {
		return "", false
	}
	return id, hmac.Equal([]byte(sig), []byte(g.mac(id)))
}

func (g *guard) mac(id string) string {
	h := hmac.New(sha256.New, g.key)
	h.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// safeNext keeps only a local path, so the link cannot redirect to another site.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}
	return next
}

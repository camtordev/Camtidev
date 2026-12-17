package replica

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"
)

// Paths of the sessions.
const (
	SessionScriptPath = PathPrefix + "session.js"
	SessionStatusPath = PathPrefix + "session/status"
	SessionResetPath  = PathPrefix + "session/reset"
	SessionRolePath   = PathPrefix + "session/role"
	RolesPath         = PathPrefix + "roles"
)

// sessionStatus is the answer of SessionStatusPath, polled by the loading page.
type sessionStatus struct {
	State    SessionState `json:"state"`
	Position int          `json:"position,omitempty"`
	Message  string       `json:"message"`
	Notice   string       `json:"notice,omitempty"`
}

// sessionRoutes adds the paths of the sessions; without sessions they answer 404.
func (s *Server) sessionRoutes(mux *http.ServeMux, pg pages) {
	if s.deps.Sessions == nil {
		return
	}
	mux.HandleFunc("GET "+SessionScriptPath, s.serveAsset("session.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET "+SessionStatusPath, s.sessionStatus)
	mux.HandleFunc("POST "+SessionResetPath, s.sessionReset)
	mux.HandleFunc("GET "+RolesPath, s.roles)
	mux.HandleFunc("POST "+SessionRolePath, s.sessionRole(pg))
}

// toSession sends each request to the application of its session; while the session is not ready a
// page navigation gets the loading page and any other request 503 (CA-REP-01.2, CA-REP-05.1).
func (s *Server) toSession(pg pages, next http.Handler) http.Handler {
	if s.deps.Sessions == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acc, ok := sessionOf(r)
		if !ok {
			pg.error(w, r, http.StatusForbidden, "replica.access.forbidden")
			return
		}
		sess := s.deps.Sessions.Ensure(r.Context(), acc.ID)
		if sess.State != StateReady {
			if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
				s.loadingPage(w, sess)
				return
			}
			w.Header().Set("Retry-After", "2")
			pg.error(w, r, http.StatusServiceUnavailable, s.statusKey(sess))
			return
		}
		up, err := url.Parse(sess.Upstream)
		if err != nil {
			pg.error(w, r, http.StatusBadGateway, "replica.upstream.unavailable")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), upstreamKey{}, up)))
	})
}

func (s *Server) statusKey(sess AppSession) string {
	switch sess.State {
	case StateWaiting:
		return "replica.session.waiting"
	case StateFailed:
		return "replica.session.failed"
	default:
		return "replica.session.preparing"
	}
}

func (s *Server) status(sess AppSession) sessionStatus {
	lang, tr := s.opts.Config.Language, s.deps.Translator
	st := sessionStatus{State: sess.State, Position: sess.Position}
	if sess.State == StateWaiting {
		st.Message = tr.T(lang, "replica.session.waiting", sess.Position)
	} else {
		st.Message = tr.T(lang, s.statusKey(sess))
	}
	if sess.Notice {
		st.Notice = tr.T(lang, "replica.session.expired")
	}
	return st
}

// loadingPage shows that the session is being prepared or waits for a place, with the notice of a
// session closed for inactivity; its script polls the status and reloads when ready.
func (s *Server) loadingPage(w http.ResponseWriter, sess AppSession) {
	st := s.status(sess)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", widgetCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	lang := html.EscapeString(s.opts.Config.Language)
	notice := ""
	if st.Notice != "" {
		notice = `<p id="bunji-notice" role="alert">` + html.EscapeString(st.Notice) + `</p>`
	}
	_, _ = w.Write([]byte(`<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8"><title>Bunji</title>` +
		`<link rel="stylesheet" href="` + WidgetCSSPath + `"></head><body class="bunji-loading">` + notice +
		`<p id="bunji-status" role="status" aria-busy="true" data-state="` + string(st.State) + `">` +
		html.EscapeString(st.Message) + `</p><script src="` + SessionScriptPath + `"></script></body></html>`))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// setAppCookies gives the browser the cookies of a login of the application, on the replica's host.
func setAppCookies(w http.ResponseWriter, cookies []*http.Cookie) {
	for _, c := range cookies {
		http.SetCookie(w, &http.Cookie{Name: c.Name, Value: c.Value, Path: "/", HttpOnly: c.HttpOnly,
			SameSite: http.SameSiteLaxMode})
	}
}

func (s *Server) sessionStatus(w http.ResponseWriter, r *http.Request) {
	acc, ok := sessionOf(r)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "no session"})
		return
	}
	sess := s.deps.Sessions.Ensure(r.Context(), acc.ID)
	if sess.State == StateReady {
		setAppCookies(w, s.deps.Sessions.TakeCookies(acc.ID))
	}
	writeJSON(w, http.StatusOK, s.status(sess))
}

// sessionReset closes the session and starts a new one from the template (CA-REP-03.1).
func (s *Server) sessionReset(w http.ResponseWriter, r *http.Request) {
	acc, ok := sessionOf(r)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "no session"})
		return
	}
	sess, err := s.deps.Sessions.Reset(r.Context(), acc.ID)
	if err != nil {
		s.deps.Logger.WarnContext(r.Context(), "reset session", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "reset failed"})
		return
	}
	if s.deps.OnReset != nil {
		s.deps.OnReset(acc.ID)
	}
	writeJSON(w, http.StatusOK, s.status(sess))
}

// roles lists the published roles and the current one (CA-REP-04.1).
func (s *Server) roles(w http.ResponseWriter, r *http.Request) {
	acc, ok := sessionOf(r)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "no session"})
		return
	}
	sess := s.deps.Sessions.Ensure(r.Context(), acc.ID)
	writeJSON(w, http.StatusOK, map[string]any{"roles": s.deps.Sessions.Roles(), "role": sess.Role})
}

// sessionRole logs the session in again with the chosen role (CA-REP-04.2).
func (s *Server) sessionRole(pg pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		acc, ok := sessionOf(r)
		var body struct {
			Role string `json:"role"`
		}
		if !ok || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
			return
		}
		cookies, err := s.deps.Sessions.SetRole(r.Context(), acc.ID, body.Role)
		switch {
		case errors.Is(err, ErrUnknownRole):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown role"})
		case errors.Is(err, ErrNoSession):
			pg.error(w, r, http.StatusConflict, "replica.session.preparing")
		case err != nil:
			s.deps.Logger.WarnContext(r.Context(), "change role", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "login failed"})
		default:
			setAppCookies(w, cookies)
			writeJSON(w, http.StatusOK, map[string]string{"role": body.Role})
		}
	}
}

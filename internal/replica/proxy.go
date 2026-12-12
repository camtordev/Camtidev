package replica

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// newProxy returns the reverse proxy to the application. WebSocket upgrades pass through, since
// httputil.ReverseProxy handles them itself; HTML responses get the widget (CA-REP-08.1).
func (s *Server) newProxy(pg pages) *httputil.ReverseProxy {
	up := s.opts.Upstream
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(up)
			r.SetXForwarded()
			stripReplicaCredentials(r.Out, s.opts.Config.Access.BasicAuth != nil)
			// Ask for an identity body so HTML can be rewritten; gzip is still decoded if sent.
			r.Out.Header.Set("Accept-Encoding", "identity")
		},
		ModifyResponse: s.modify,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			s.deps.Logger.WarnContext(r.Context(), "upstream failed", "path", r.URL.Path, "error", err)
			pg.error(w, r, http.StatusBadGateway, "replica.upstream.unavailable")
		},
	}
}

// stripReplicaCredentials removes the session cookie of the replica and, when the replica uses
// basic authentication, its Authorization header, so the app never sees them.
func stripReplicaCredentials(out *http.Request, basic bool) {
	if basic {
		out.Header.Del("Authorization")
	}
	cookies := out.Cookies()
	out.Header.Del("Cookie")
	for _, c := range cookies {
		if c.Name != CookieName {
			out.AddCookie(c)
		}
	}
}

// rewriteLocation turns a redirect to the upstream host into a local path, so the client stays on
// the replica.
func rewriteLocation(resp *http.Response, up *url.URL) {
	loc := resp.Header.Get("Location")
	if loc == "" {
		return
	}
	u, err := url.Parse(loc)
	if err != nil || !u.IsAbs() || !strings.EqualFold(u.Host, up.Host) {
		return
	}
	u.Scheme, u.Host, u.User = "", "", nil
	if u.Path == "" {
		u.Path = "/"
	}
	resp.Header.Set("Location", u.String())
}

package replica

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// OAuthFileName is the file of the package with the login providers the replica simulates (HU-REP-09).
const OAuthFileName = "oauth.json"

// OAuthPath is where the replica serves the login simulator under its own domain.
const OAuthPath = PathPrefix + "oauth/"

// OAuthProvider is a login provider of the simulator catalog: its real hosts and how the paths the
// browser opens map to the paths of the simulator.
type OAuthProvider struct {
	ID     string       `json:"id"`
	Hosts  []string     `json:"hosts"`
	Routes []OAuthRoute `json:"routes"`
}

// OAuthRoute maps a path of the provider, with * for one segment and a final ** for the rest, to a
// path of the simulator; an empty To keeps the path.
type OAuthRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	To     string `json:"to,omitempty"`
}

// OAuth is the login simulator of the package and the providers it stands in for.
type OAuth struct {
	// Upstream is the base URL of the simulator, such as http://oidc:8080.
	Upstream  *url.URL
	Providers []OAuthProvider
}

// ReadOAuth reads oauth.json of a package folder; a package without it simulates no login.
func ReadOAuth(dir string) ([]OAuthProvider, error) {
	data, err := os.ReadFile(filepath.Join(dir, OAuthFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("replica: read %s: %w", OAuthFileName, err)
	}
	var ps []OAuthProvider
	if err := json.Unmarshal(data, &ps); err != nil {
		return nil, fmt.Errorf("replica: decode %s: %w", OAuthFileName, err)
	}
	return ps, nil
}

// providerOf returns the provider whose hosts include host.
func (o *OAuth) providerOf(host string) (OAuthProvider, bool) {
	host = strings.ToLower(host)
	for _, p := range o.Providers {
		for _, h := range p.Hosts {
			if strings.EqualFold(h, host) {
				return p, true
			}
		}
	}
	return OAuthProvider{}, false
}

// toSimulator points a redirect towards a login provider of the catalog to the simulator the replica
// serves, keeping the path and the query (CA-REP-09.1).
func (s *Server) toSimulator(resp *http.Response) {
	o := s.opts.OAuth
	loc := resp.Header.Get("Location")
	if o == nil || o.Upstream == nil || loc == "" {
		return
	}
	u, err := url.Parse(loc)
	if err != nil || !u.IsAbs() {
		return
	}
	p, ok := o.providerOf(u.Hostname())
	if !ok {
		return
	}
	u.Scheme, u.Host, u.User = "", "", nil
	u.Path = OAuthPath + p.ID + "/" + strings.TrimPrefix(u.Path, "/")
	u.RawPath = ""
	resp.Header.Set("Location", u.String())
}

// oauth serves the login simulator under the domain of the replica, so the browser never reaches the
// real provider (CA-REP-09.2). Only the routes of the catalog pass.
func (s *Server) oauth(pg pages) http.Handler {
	o := s.opts.OAuth
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(o.Upstream)
			r.Out.URL.Path, r.Out.URL.RawPath = r.In.URL.Path, ""
			stripReplicaCredentials(r.Out, s.opts.Config.Access.BasicAuth != nil)
		},
		ModifyResponse: func(resp *http.Response) error {
			s.fromSimulator(resp)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			s.deps.Logger.WarnContext(r.Context(), "login simulator failed", "error", err)
			pg.error(w, r, http.StatusBadGateway, "replica.upstream.unavailable")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, OAuthPath), "/")
		target, ok := o.route(id, r.Method, "/"+rest)
		if !ok {
			http.NotFound(w, r)
			return
		}
		r2 := r.Clone(context.WithValue(r.Context(), oauthIDKey{}, id))
		r2.URL.Path = target
		q := s.publicRedirect(r.URL.Query())
		if strings.HasSuffix(target, "/authorize") {
			q = openIDRequest(q)
		}
		r2.URL.RawQuery = q.Encode()
		proxy.ServeHTTP(w, r2)
	})
}

// route maps a path of provider id to the path of the simulator.
func (o *OAuth) route(id, method, path string) (string, bool) {
	for _, p := range o.Providers {
		if p.ID != id {
			continue
		}
		for _, rt := range p.Routes {
			if rt.Method == method && matchPattern(rt.Path, path) {
				if rt.To == "" {
					return path, true
				}
				return rt.To, true
			}
		}
	}
	return "", false
}

// publicRedirect points redirect_uri to the replica, keeping its path, so the simulator sends the
// browser back through the replica and not to the address the application had in the run.
func (s *Server) publicRedirect(q url.Values) url.Values {
	ru, err := url.Parse(q.Get("redirect_uri"))
	pub, perr := url.Parse(s.opts.Config.PublicURL)
	if q.Get("redirect_uri") == "" || err != nil || perr != nil || pub.Host == "" {
		return q
	}
	ru.Scheme, ru.Host, ru.User = pub.Scheme, pub.Host, nil
	if base := s.opts.Config.BasePath(); base != "" && !strings.HasPrefix(ru.Path, base+"/") {
		ru.Path = base + ru.Path
	}
	q.Set("redirect_uri", ru.String())
	return q
}

// openIDRequest completes the query of a login: the simulator only speaks OpenID Connect, while the application may ask
// its provider for plain OAuth ("profile" to Google, "user:email" to GitHub, which needs no response_type).
func openIDRequest(q url.Values) url.Values {
	if scopes := strings.Fields(strings.ReplaceAll(q.Get("scope"), ",", " ")); !slices.Contains(scopes, "openid") {
		q.Set("scope", strings.Join(append([]string{"openid"}, scopes...), " "))
	}
	if q.Get("response_type") == "" {
		q.Set("response_type", "code")
	}
	return q
}

// oauthIDKey carries the provider of a request to the simulator.
type oauthIDKey struct{}

// fromSimulator keeps a redirect to a page of the simulator itself under the replica.
func (s *Server) fromSimulator(resp *http.Response) {
	loc := resp.Header.Get("Location")
	u, err := url.Parse(loc)
	if loc == "" || err != nil || !u.IsAbs() || !strings.EqualFold(u.Host, s.opts.OAuth.Upstream.Host) {
		return
	}
	id, _ := resp.Request.Context().Value(oauthIDKey{}).(string)
	u.Scheme, u.Host, u.User = "", "", nil
	u.Path = OAuthPath + id + u.Path
	resp.Header.Set("Location", u.String())
}

// matchPattern matches a path against a pattern of the catalog: * is one segment and a final ** is
// the rest of the path.
func matchPattern(pattern, path string) bool {
	ps := strings.Split(strings.Trim(pattern, "/"), "/")
	xs := strings.Split(strings.Trim(path, "/"), "/")
	for i, p := range ps {
		if p == "**" && i == len(ps)-1 {
			return true
		}
		if i >= len(xs) || (p != "*" && p != xs[i]) {
			return false
		}
	}
	return len(ps) == len(xs)
}

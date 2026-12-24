package proxy

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/simulators/catalog"
)

const maxBody = 1 << 20

func (p *Proxy) handle(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if host == "" && r.TLS != nil {
		host = r.TLS.ServerName
	}
	r.Host = host
	sim := p.cfg.Catalog.ForHost(host)
	p.cfg.Log.Add(entryOf(host, r, sim), p.cfg.Now())
	if sim == nil {
		writeError(w, http.StatusBadGateway, "no simulator for host "+hostOnly(host))
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, maxBody))
	q := catalog.NewRequest(r, body)
	route := sim.Match(q)
	if route == nil {
		writeError(w, http.StatusNotFound, "simulator "+sim.ID+" has no route for "+r.Method+" "+r.URL.Path)
		return
	}
	if route.Capture {
		p.cfg.Captures.add(sim.ID, q)
	}
	if route.Forward != nil {
		p.forward(w, r, route.Forward, body)
		return
	}
	p.answer(w, sim.ID, route, q)
}

func (p *Proxy) answer(w http.ResponseWriter, simID string, route *catalog.Route, q catalog.Request) {
	seq := p.cfg.Captures.next(simID)
	out, err := catalog.Render(route.Body, q, seq)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for k, v := range route.Headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(route.Status)
	_, _ = io.WriteString(w, out)
	if route.Webhook != nil {
		go p.notify(route.Webhook, q, seq)
	}
}

// forward sends the request to a component of the sandbox.
func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, f *catalog.Forward, body []byte) {
	base, ok := p.cfg.Components[f.To]
	if !ok {
		writeError(w, http.StatusBadGateway, "component "+f.To+" is not available")
		return
	}
	target, err := url.Parse(base)
	if err != nil {
		writeError(w, http.StatusBadGateway, "component "+f.To+" has a bad address")
		return
	}
	path := r.URL.Path
	if f.Path != "" {
		path = f.Path
	}
	if b := bucketOf(r.Host); f.PathStyleBucket && b != "" {
		path = "/" + b + path
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			out := pr.Out
			out.URL.Scheme, out.URL.Host, out.URL.Path, out.URL.RawPath = target.Scheme, target.Host, path, ""
			out.Host = r.Host
			toLogin(out, path, r)
			out.Body = io.NopCloser(bytes.NewReader(body))
			out.ContentLength = int64(len(body))
			if f.Banner != "" {
				out.Header.Del("Accept-Encoding")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			returnToOrigin(resp, r.Referer())
			return addBanner(resp, f.Banner)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadGateway, "component "+f.To+": "+err.Error())
		},
	}
	rp.ServeHTTP(w, r)
}

// loginIssuer is the host that the login simulator sees in every request: it signs a token for the host that asks for
// it and rejects it at another one, but a provider has several (oauth2.googleapis.com and www.googleapis.com).
const loginIssuer = "accounts.google.com"

// toLogin adapts a request to the login simulator. Google also takes the token of the user in the query, as passport
// sends it; the simulator, only in the header.
func toLogin(out *http.Request, path string, in *http.Request) {
	if !strings.HasPrefix(path, "/default/") {
		return
	}
	out.Host = loginIssuer
	out.Header.Set("X-Forwarded-Proto", "https")
	q := in.URL.Query()
	switch {
	case strings.HasSuffix(path, "/authorize"):
		out.URL.RawQuery = openIDRequest(q).Encode()
	case strings.HasSuffix(path, "/userinfo") && in.Header.Get("Authorization") == "" && q.Get("access_token") != "":
		out.Header.Set("Authorization", "Bearer "+q.Get("access_token"))
	}
}

// openIDRequest completes the query of a login: the simulator only speaks OpenID Connect, while an application may ask
// a real provider for plain OAuth ("profile" to Google, "user:email" to GitHub, which needs no response_type).
func openIDRequest(q url.Values) url.Values {
	if scopes := strings.Fields(strings.ReplaceAll(q.Get("scope"), ",", " ")); !slices.Contains(scopes, "openid") {
		q.Set("scope", strings.Join(append([]string{"openid"}, scopes...), " "))
	}
	if q.Get("response_type") == "" {
		q.Set("response_type", "code")
	}
	return q
}

// returnToOrigin sends the browser back to the address it came from when a login returns to another loopback address.
// Many applications write http://localhost:3000/callback in their code, but the sandbox publishes them at
// http://127.0.0.1:<port>: there the browser would arrive without the cookies of its session.
func returnToOrigin(resp *http.Response, referer string) {
	back, err := url.Parse(resp.Header.Get("Location"))
	from, ferr := url.Parse(referer)
	if err != nil || ferr != nil || !isLoopback(back.Hostname()) || !isLoopback(from.Hostname()) {
		return
	}
	back.Scheme, back.Host = from.Scheme, from.Host
	resp.Header.Set("Location", back.String())
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func bucketOf(host string) string {
	h := hostOnly(host)
	if i := strings.Index(h, ".s3"); i > 0 {
		return h[:i]
	}
	return ""
}

// notify calls the application back. Only addresses inside the sandbox are allowed, so a request can never make the
// simulator reach the internet.
func (p *Proxy) notify(wh *catalog.Webhook, q catalog.Request, seq int) {
	target, err := catalog.Render(wh.URL, q, seq)
	if err != nil || !internalURL(target) {
		return
	}
	body, err := catalog.Render(wh.Body, q, seq)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		return
	}
	ct := wh.ContentType
	if ct == "" {
		ct = "application/json"
	}
	req.Header.Set("Content-Type", ct)
	if resp, err := p.cfg.HTTPClient.Do(req); err == nil {
		_ = resp.Body.Close()
	}
}

func internalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	h := u.Hostname()
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return !strings.Contains(h, ".") || strings.HasSuffix(h, ".internal")
}

// addBanner puts a visible notice at the start of the body of an HTML response, so the screens of a simulated
// provider say they are a simulation (CA-SIM-02.4).
func addBanner(resp *http.Response, banner string) error {
	if banner == "" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody*8))
	_ = resp.Body.Close()
	if err != nil {
		return fmt.Errorf("proxy: read provider page: %w", err)
	}
	div := `<div style="background:#b45309;color:#fff;padding:8px;text-align:center;font:600 14px sans-serif">` +
		html.EscapeString(banner) + `</div>`
	text := string(data)
	if i := strings.Index(strings.ToLower(text), "<body"); i >= 0 {
		if j := strings.IndexByte(text[i:], '>'); j >= 0 {
			text = text[:i+j+1] + div + text[i+j+1:]
		}
	} else {
		text = div + text
	}
	resp.Body = io.NopCloser(strings.NewReader(text))
	resp.ContentLength = int64(len(text))
	resp.Header.Set("Content-Length", strconv.Itoa(len(text)))
	return nil
}

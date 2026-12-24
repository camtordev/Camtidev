package replica

import (
	"bytes"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The application always sees the host with which it was explored, 127.0.0.1 (D-18): many refuse any other one (the
// ALLOWED_HOSTS of Django, the config.hosts of Rails), and its container has a name that no browser can open. What the
// application writes with that host leaves the replica with the public address.

// appHost is the host that the application at up sees.
func appHost(up *url.URL) string {
	port := up.Port()
	if port == "" {
		port = "80"
	}
	return net.JoinHostPort("127.0.0.1", port)
}

// asLocal gives a request the host of the application, also in the headers that a protection against forged requests
// compares with it. seen is the host that the browser used.
func (s *Server) asLocal(out *http.Request, up *url.URL, seen string) {
	host := appHost(up)
	out.Host = host
	out.Header.Set("X-Forwarded-Host", host)
	pub, err := url.Parse(s.opts.Config.PublicURL)
	for _, name := range []string{"Origin", "Referer"} {
		u, uerr := url.Parse(out.Header.Get(name))
		if uerr != nil || u.Host == "" || !strings.EqualFold(u.Host, seen) &&
			(err != nil || !strings.EqualFold(u.Host, pub.Host)) {
			continue
		}
		u.Scheme, u.Host = "http", host
		out.Header.Set(name, u.String())
	}
}

// rewritable are the types of the texts where an application writes its own address.
var rewritable = []string{"text/html", "application/json", "text/javascript", "application/javascript", "text/css",
	"application/xml", "text/xml"}

// publish changes, in a text of the application, its own address by the public one of the replica.
func (s *Server) publish(resp *http.Response) error {
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(rewritable, mt) || !hasBody(resp) || !readable(resp) {
		return nil
	}
	body, err := readBody(resp)
	if err != nil || body == nil {
		return err
	}
	out := s.publicAddresses(body, s.upstream(resp.Request))
	if tag := resp.Header.Get("ETag"); bytes.Equal(out, body) && tag != "" {
		defer resp.Header.Set("ETag", tag) // the browser can keep it
	}
	replaceBody(resp, out)
	return nil
}

// readable reports whether readBody understands the encoding of a response.
func readable(resp *http.Response) bool {
	return slices.Contains([]string{"", "identity", "gzip"}, resp.Header.Get("Content-Encoding"))
}

// publicAddresses changes the addresses of body, also as JSON escapes them.
func (s *Server) publicAddresses(body []byte, up *url.URL) []byte {
	public := strings.TrimSuffix(s.opts.Config.PublicURL, "/")
	if public == "" {
		return body
	}
	host := appHost(up)
	escape := func(address string) string { return strings.ReplaceAll(address, "/", `\/`) }
	for _, scheme := range []string{"http://", "https://"} {
		body = bytes.ReplaceAll(body, []byte(scheme+host), []byte(public))
		body = bytes.ReplaceAll(body, []byte(escape(scheme+host)), []byte(escape(public)))
	}
	return body
}

func hasBody(resp *http.Response) bool {
	return resp.Request.Method != http.MethodHead && resp.StatusCode >= 200 &&
		resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotModified
}

// replaceBody gives resp a body without encoding.
func replaceBody(resp *http.Response, body []byte) {
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("ETag")
}

// containerTransport sends to the container of the application the requests to the host that the application knows,
// which the login of a session follows as a browser does.
type containerTransport struct {
	up   *url.URL
	next http.RoundTripper
}

func (t containerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	if r.URL.Host != appHost(t.up) {
		return next.RoundTrip(r)
	}
	out := r.Clone(r.Context())
	out.Host, out.URL.Host = appHost(t.up), t.up.Host
	resp, err := next.RoundTrip(out)
	if resp != nil {
		resp.Request = r // the client resolves the addresses of the page against it
	}
	return resp, err
}

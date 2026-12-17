package replica

import (
	"bytes"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// underBase serves h under base, such as /demo, for a replica behind a reverse proxy (CA-EMP-04.1): the prefix
// is removed from each request and put back in redirects, cookie paths and the root-relative links of HTML pages.
// Links built by the JavaScript of the app are not rewritten.
func underBase(base string, h http.Handler) http.Handler {
	if base == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == base {
			http.Redirect(w, r, base+"/", http.StatusMovedPermanently)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, base+"/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + rest
		r2.URL.RawPath = ""
		r2.RequestURI = r2.URL.RequestURI()
		bw := &baseWriter{ResponseWriter: w, base: base}
		h.ServeHTTP(bw, r2)
		bw.finish()
	})
}

// baseWriter rewrites the headers of a response and buffers HTML bodies to rewrite their links.
type baseWriter struct {
	http.ResponseWriter
	base    string
	status  int
	html    bool
	started bool
	buf     bytes.Buffer
}

func (b *baseWriter) WriteHeader(code int) {
	if b.started {
		return
	}
	b.started = true
	b.status = code
	hd := b.Header()
	if loc := hd.Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") {
		hd.Set("Location", b.base+loc)
	}
	if cookies := hd.Values("Set-Cookie"); len(cookies) > 0 {
		hd.Del("Set-Cookie")
		for _, c := range cookies {
			hd.Add("Set-Cookie", cookiePath.ReplaceAllString(c, "${1}"+b.base+"/"))
		}
	}
	b.html = strings.HasPrefix(hd.Get("Content-Type"), "text/html")
	if b.html {
		hd.Del("Content-Length")
		return
	}
	b.ResponseWriter.WriteHeader(code)
}

func (b *baseWriter) Write(p []byte) (int, error) {
	if !b.started {
		b.WriteHeader(http.StatusOK)
	}
	if b.html {
		return b.buf.Write(p)
	}
	n, err := b.ResponseWriter.Write(p)
	if err != nil {
		return n, fmt.Errorf("replica: write: %w", err)
	}
	return n, nil
}

// Flush passes through for streamed answers, such as the SSE of the agent; HTML is sent at the end.
func (b *baseWriter) Flush() {
	if f, ok := b.ResponseWriter.(http.Flusher); ok && !b.html {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController and the WebSocket upgrade reach the real writer.
func (b *baseWriter) Unwrap() http.ResponseWriter { return b.ResponseWriter }

func (b *baseWriter) finish() {
	if !b.html {
		return
	}
	body := rootLink.ReplaceAll(b.buf.Bytes(), []byte("${1}"+b.base+"/${2}"))
	b.ResponseWriter.Header().Set("Content-Length", strconv.Itoa(len(body)))
	b.ResponseWriter.WriteHeader(b.status)
	_, _ = b.ResponseWriter.Write(body)
}

var (
	// cookiePath matches the Path attribute of a Set-Cookie value that starts at the root.
	cookiePath = regexp.MustCompile(`(?i)(;\s*path=)/`)
	// rootLink matches href, src and action attributes whose value is a root-relative path (not //host).
	rootLink = regexp.MustCompile(`((?:href|src|action)\s*=\s*["'])/([^/])`)
)

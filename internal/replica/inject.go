package replica

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
)

// maxHTML bounds the HTML pages the replica rewrites; bigger pages pass unchanged.
const maxHTML = 16 << 20

// modify rewrites redirects and injects the widget and the indicators into HTML responses.
func (s *Server) modify(resp *http.Response) error {
	rewriteLocation(resp, s.upstream(resp.Request))
	s.toSimulator(resp)
	if !injectable(resp) {
		return nil
	}
	body, err := readBody(resp)
	if err != nil {
		return err
	}
	if body == nil {
		return nil
	}
	snippet, err := s.snippet(resp.Request.URL.Path)
	if err != nil {
		return err
	}
	out := insert(body, snippet)
	resp.Body = io.NopCloser(bytes.NewReader(out))
	resp.ContentLength = int64(len(out))
	resp.Header.Set("Content-Length", strconv.Itoa(len(out)))
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("ETag")
	return nil
}

// injectable reports an HTML response with a body.
func injectable(resp *http.Response) bool {
	if resp.Request.Method == http.MethodHead || resp.StatusCode < 200 ||
		resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified {
		return false
	}
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mt != "text/html" {
		return false
	}
	enc := resp.Header.Get("Content-Encoding")
	return enc == "" || enc == "identity" || enc == "gzip"
}

// readBody reads the body, decoding gzip. It returns nil, leaving the response unchanged, for a
// page bigger than maxHTML.
func readBody(resp *http.Response) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxHTML+1))
	if err != nil {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("replica: read upstream body: %w", err)
	}
	if len(raw) > maxHTML {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(raw), resp.Body), resp.Body}
		return nil, nil
	}
	_ = resp.Body.Close()
	if resp.Header.Get("Content-Encoding") != "gzip" {
		return raw, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("replica: decode upstream gzip: %w", err)
	}
	plain, err := io.ReadAll(io.LimitReader(zr, maxHTML))
	if err != nil {
		return nil, fmt.Errorf("replica: decode upstream gzip: %w", err)
	}
	return plain, nil
}

// snippet is the HTML added to every page: the widget styles, the page configuration as inert JSON
// and the widget script. json.Marshal escapes <, > and &, so no text can close the script element.
func (s *Server) snippet(path string) ([]byte, error) {
	cfg, err := json.Marshal(s.pageConfig(path))
	if err != nil {
		return nil, fmt.Errorf("replica: encode page config: %w", err)
	}
	var b bytes.Buffer
	b.WriteString(`<link rel="stylesheet" href="` + WidgetCSSPath + `" data-bunji="">`)
	b.WriteString(`<script type="application/json" id="bunji-config">`)
	b.Write(cfg)
	b.WriteString(`</script><script src="` + WidgetJSPath + `" defer data-bunji=""></script>`)
	return b.Bytes(), nil
}

// insert places snippet before </head>, else after <body ...>, else at the start.
func insert(page, snippet []byte) []byte {
	lower := bytes.ToLower(page)
	at := bytes.Index(lower, []byte("</head>"))
	if at < 0 {
		if b := bytes.Index(lower, []byte("<body")); b >= 0 {
			if end := bytes.IndexByte(lower[b:], '>'); end >= 0 {
				at = b + end + 1
			}
		}
	}
	if at < 0 {
		at = 0
	}
	out := make([]byte, 0, len(page)+len(snippet))
	out = append(out, page[:at]...)
	out = append(out, snippet...)
	return append(out, page[at:]...)
}

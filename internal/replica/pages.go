package replica

import (
	"html"
	"net/http"
)

// pages writes the pages of the replica itself, such as access errors.
type pages struct {
	tr   Translator
	lang string
}

// error writes a minimal HTML error page with a translated message.
func (p pages) error(w http.ResponseWriter, _ *http.Request, status int, key string) {
	msg := html.EscapeString(p.tr.T(p.lang, key))
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", widgetCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="` + html.EscapeString(p.lang) + `"><head><meta charset="utf-8">` +
		`<title>Camtidev</title></head><body><p>` + msg + `</p></body></html>`))
}

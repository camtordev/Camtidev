package replica

import (
	"embed"
	"net/http"
)

// assets holds the widget bundle written by `go generate ./web/widget/...` (esbuild, ADR-019).
//
//go:embed assets/widget.js assets/widget.css assets/session.js
var assets embed.FS

// widgetCSP is the Content-Security-Policy of every resource of the replica itself: only scripts,
// styles and connections from the replica, no inline scripts, no plugins, no framing by others
// (CA-AGE-10.2).
const widgetCSP = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " +
	"img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

// serveAsset serves one embedded widget file with the restrictive headers.
func (s *Server) serveAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := assets.ReadFile("assets/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", contentType)
		h.Set("Content-Security-Policy", widgetCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		_, _ = w.Write(data)
	}
}

package replica

import (
	"encoding/json"
	"net/http"

	"github.com/camtordev/camtidev/internal/agent"
)

// maxQuestion bounds the body of a question.
const maxQuestion = 16 << 10

// ask receives a question by POST and streams the answer events as Server-Sent Events (ADR-020).
func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	var q agent.Question
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxQuestion)).Decode(&q); err != nil {
		http.Error(w, "invalid question", http.StatusBadRequest)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	h.Set("Content-Security-Policy", widgetCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	emit := func(e agent.Event) {
		data, err := json.Marshal(e)
		if err != nil {
			return
		}
		_, _ = w.Write([]byte("event: " + string(e.Type) + "\ndata: "))
		_, _ = w.Write(data)
		_, _ = w.Write([]byte("\n\n"))
		flusher.Flush()
	}
	if err := s.deps.Agent.Ask(r.Context(), q, emit); err != nil {
		s.deps.Logger.WarnContext(r.Context(), "agent failed", "error", err)
	}
}

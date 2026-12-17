package replica

import (
	"encoding/json"
	"net/http"

	"github.com/camtordev/bunji/internal/agent"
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
	if acc, ok := sessionOf(r); ok {
		q.Session = acc.ID
		if s.deps.Sessions != nil {
			q.Role = s.deps.Sessions.RoleOf(acc.ID)
		}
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
	if s.limited(r, q, emit) {
		return
	}
	if err := s.deps.Agent.Ask(r.Context(), q, emit); err != nil {
		s.deps.Logger.WarnContext(r.Context(), "agent failed", "error", err)
	}
}

// limited counts the question and, when a limit is reached, answers with its message without calling
// the agent, so the LLM is not called (CA-AGE-07.1).
func (s *Server) limited(r *http.Request, q agent.Question, emit agent.Emit) bool {
	cfg := s.opts.Config.Agent
	if cfg.QuestionsPerSession <= 0 && cfg.QuestionsPerDay <= 0 {
		return false
	}
	lang := agent.DetectLang(q.Text, s.opts.Config.Language)
	reached, used, err := s.deps.Access.TakeQuestion(r.Context(), q.Session, cfg)
	if err != nil {
		s.deps.Logger.WarnContext(r.Context(), "agent limits unavailable", "error", err)
		emit(agent.Event{Type: agent.EventError, Message: s.deps.Translator.T(lang, "agent.error.failed")})
		return true
	}
	if cfg.QuestionsPerDay > 0 && reached == LimitNone && float64(used) >= alertShare*float64(cfg.QuestionsPerDay) &&
		float64(used-1) < alertShare*float64(cfg.QuestionsPerDay) {
		s.deps.Logger.WarnContext(r.Context(), "agent daily questions near the limit", "used", used,
			"limit", cfg.QuestionsPerDay)
	}
	if reached == LimitNone {
		return false
	}
	s.deps.Logger.InfoContext(r.Context(), "agent limit reached", "limit", string(reached))
	text := s.deps.Translator.T(lang, "agent.limit."+string(reached))
	emit(agent.Event{Type: agent.EventAnswer, Answer: &agent.Answer{Kind: agent.KindLimit, Text: text}})
	return true
}

// maxPosition bounds the body of a position.
const maxPosition = 4 << 10

// track receives the page of a client that follows a guide and answers the guide from there, as JSON
// (HU-AGE-02). An agent that does not follow guides answers that there is none.
func (s *Server) track(w http.ResponseWriter, r *http.Request) {
	var p agent.Position
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPosition)).Decode(&p); err != nil {
		http.Error(w, "invalid position", http.StatusBadRequest)
		return
	}
	progress := agent.Progress{Status: agent.ProgressNone}
	if t, ok := s.deps.Agent.(agent.Tracker); ok {
		if acc, ok := sessionOf(r); ok {
			p.Session = acc.ID
			if s.deps.Sessions != nil {
				p.Role = s.deps.Sessions.RoleOf(acc.ID)
			}
			progress = t.Track(p)
		}
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(progress)
}

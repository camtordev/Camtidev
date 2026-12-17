package agent

import (
	"slices"
	"sync"
)

// Bounds of the conversation memory (HU-AGE-09).
const (
	// MaxTurns is how many past turns of a session go with a question.
	MaxTurns = 6
	// maxConversations bounds the sessions kept in memory; the oldest is dropped first.
	maxConversations = 1000
)

// turn is one question and the text of its answer.
type turn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// history keeps the last turns of each session in the memory of the process; it is never shared
// between sessions and never written to disk.
type history struct {
	mu    sync.Mutex
	turns map[string][]turn
	order []string
}

func newHistory() *history { return &history{turns: map[string][]turn{}} }

// get returns a copy of the turns of session.
func (h *history) get(session string) []turn {
	if session == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.turns[session])
}

// add appends a turn to session, keeping the last MaxTurns.
func (h *history) add(session string, t turn) {
	if session == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.turns[session]; !ok {
		h.order = append(h.order, session)
		if len(h.order) > maxConversations {
			delete(h.turns, h.order[0])
			h.order = h.order[1:]
		}
	}
	ts := append(h.turns[session], t)
	if len(ts) > MaxTurns {
		ts = ts[len(ts)-MaxTurns:]
	}
	h.turns[session] = ts
}

// forget drops the turns of session.
func (h *history) forget(session string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.turns[session]; !ok {
		return
	}
	delete(h.turns, session)
	h.order = slices.DeleteFunc(h.order, func(s string) bool { return s == session })
}

// Forget drops the conversation of a session; the replica calls it when the session is reset or
// closed (CA-AGE-09.2).
func (a *Guide) Forget(session string) { a.hist.forget(session) }

// remember keeps the turn of an answered question.
func (a *Guide) remember(q Question, ans *Answer) {
	a.hist.add(q.Session, turn{Question: q.Text, Answer: ans.Text})
}

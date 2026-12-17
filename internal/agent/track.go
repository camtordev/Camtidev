package agent

import (
	"errors"
	"strings"
)

// ProgressStatus says what happened to the active guide of a session after the widget reported
// where the client is (HU-AGE-02).
type ProgressStatus string

// Progress statuses.
const (
	// ProgressNone means that the session has no guide to follow.
	ProgressNone ProgressStatus = "none"
	// ProgressOnTrack means that the page is the one of the current step (CA-AGE-02.1).
	ProgressOnTrack ProgressStatus = "on_track"
	// ProgressRecomputed means that the client left the route and the steps start again from the
	// page (CA-AGE-02.2).
	ProgressRecomputed ProgressStatus = "recomputed"
	// ProgressDone means that the guide reached its last step.
	ProgressDone ProgressStatus = "done"
	// ProgressNoRoute means that there is no route left from the page.
	ProgressNoRoute ProgressStatus = "no_route"
)

// Position is what the widget reports after a navigation or an action of a guide.
type Position struct {
	// Session and Role come from the replica, never from the client.
	Session string `json:"-"`
	Role    string `json:"-"`
	// Path is the path of the page.
	Path string `json:"path"`
	// Index is the step the widget shows; len(steps) once the last step is done.
	Index int `json:"index"`
	// Abandoned reports that the client closed the guide.
	Abandoned bool `json:"abandoned,omitempty"`
	// Resume asks to continue a guide that the client closed (CA-AGE-02.3).
	Resume bool `json:"resume,omitempty"`
}

// Progress is the guide after a Position.
type Progress struct {
	Status ProgressStatus `json:"status"`
	Steps  []Step         `json:"steps,omitempty"`
	Index  int            `json:"index"`
	// Text is a fixed message for the client, such as the notice of a new route.
	Text string `json:"text,omitempty"`
}

// Tracker follows the guides of the sessions; *Guide implements it.
type Tracker interface {
	Track(p Position) Progress
}

var _ Tracker = (*Guide)(nil)

// activeGuide is the guide a session follows: the target, its steps and the current one.
type activeGuide struct {
	target    string
	lang      string
	steps     []Step
	index     int
	abandoned bool
}

// Track moves the active guide of the session to the reported position: it stays on track when the
// page is the one of the current step or of a later one, and computes a new route from the page
// otherwise.
func (a *Guide) Track(p Position) Progress {
	g, ok := a.hist.guideOf(p.Session)
	if !ok {
		return Progress{Status: ProgressNone}
	}
	a = a.forQuestion(Question{Role: p.Role})
	a.cfg.Lang = g.lang
	switch {
	case p.Abandoned:
		g.abandoned, g.index = true, min(max(p.Index, g.index), len(g.steps))
		a.hist.setGuide(p.Session, g)
		return Progress{Status: ProgressNone}
	case p.Resume:
		g.abandoned = false
	case g.abandoned:
		return Progress{Status: ProgressNone}
	}
	if p.Index >= len(g.steps) {
		a.hist.dropGuide(p.Session)
		return Progress{Status: ProgressDone, Text: a.t("agent.guide.done")}
	}
	g.index = max(g.index, p.Index)
	return a.follow(p, g)
}

// follow checks the page against the current step and the later ones, and recomputes the route when
// the page is none of them.
func (a *Guide) follow(p Position, g activeGuide) Progress {
	scr, ok := a.graph.screenOf(p.Path)
	if ok {
		for i := g.index; i < len(g.steps); i++ {
			if g.steps[i].Screen == scr.ID {
				g.index = i
				a.hist.setGuide(p.Session, g)
				return Progress{Status: ProgressOnTrack, Steps: g.steps, Index: i}
			}
		}
	}
	steps, err := a.route(p.Path, g.target)
	switch {
	case errors.Is(err, errNoCurrent):
		// A page outside the model, such as a simulated integration: the guide waits.
		a.hist.setGuide(p.Session, g)
		return Progress{Status: ProgressOnTrack, Steps: g.steps, Index: g.index}
	case err != nil:
		a.hist.dropGuide(p.Session)
		return Progress{Status: ProgressNoRoute, Text: a.t("agent.guide.no_route")}
	case len(steps) == 0:
		a.hist.dropGuide(p.Session)
		return Progress{Status: ProgressDone, Text: a.t("agent.guide.done")}
	}
	g.steps, g.index = make([]Step, 0, len(steps)), 0
	for _, s := range steps {
		g.steps = append(g.steps, a.step(s))
	}
	a.hist.setGuide(p.Session, g)
	return Progress{Status: ProgressRecomputed, Steps: g.steps, Text: a.t("agent.guide.recomputed")}
}

// keepGuide makes the steps of a guide answer the active guide of the session; any other answer
// offers to resume a guide the client closed (CA-AGE-02.3).
func (a *Guide) keepGuide(q Question, ans *Answer) {
	if q.Session == "" {
		return
	}
	if len(ans.Steps) > 0 {
		a.hist.setGuide(q.Session, activeGuide{target: ans.target, lang: a.cfg.Lang, steps: ans.Steps})
		return
	}
	g, ok := a.hist.guideOf(q.Session)
	if !ok || !g.abandoned || g.index >= len(g.steps) || ans.Kind == KindHidden {
		return
	}
	ans.Resume = true
	ans.Text = strings.TrimSpace(ans.Text + "\n\n" + a.t("agent.guide.resume"))
}

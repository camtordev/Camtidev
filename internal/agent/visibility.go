package agent

import (
	"strings"
	"unicode/utf8"

	"github.com/camtordev/bunji/internal/model"
)

// minHiddenTitle is the shortest hidden title the agent looks for in a question.
const minHiddenTitle = 4

// hiddenTitles keeps the titles of the hidden screens that no visible screen shares, lower-cased.
func hiddenTitles(titles []string, m *model.Model) []string {
	visible := map[string]bool{}
	for _, s := range m.Screens {
		if s.Visibility != model.VisibilityHidden {
			visible[strings.ToLower(strings.TrimSpace(s.Title))] = true
		}
	}
	var out []string
	for _, t := range titles {
		t = strings.ToLower(strings.TrimSpace(t))
		if utf8.RuneCountInString(t) >= minHiddenTitle && !visible[t] {
			out = append(out, t)
		}
	}
	return out
}

// asksHidden reports whether the question names a hidden screen (CA-AGE-05.1). The agent then
// answers that it is not available, without calling the LLM, so nothing about it is described.
func (a *Guide) asksHidden(text string) bool {
	text = strings.ToLower(text)
	for _, t := range a.hidden {
		if strings.Contains(text, t) {
			return true
		}
	}
	return false
}

// withNotices puts the message of the dev of every screen with a warning or in development that
// the answer refers to before its text (CA-AGE-05.2).
func (a *Guide) withNotices(ans *Answer) *Answer {
	seen := map[string]bool{}
	var notes []string
	add := func(screen string) {
		s, ok := a.graph.screens[screen]
		if !ok || seen[screen] {
			return
		}
		seen[screen] = true
		if s.Visibility != model.VisibilityWarning && s.Visibility != model.VisibilityInDevelopment {
			return
		}
		if msg := strings.TrimSpace(s.DevMessage[a.cfg.Lang]); msg != "" {
			notes = append(notes, "> "+msg)
		}
	}
	for _, r := range ans.Refs {
		add(a.graph.screenOfID(r))
	}
	for _, s := range ans.Steps {
		add(s.Screen)
	}
	if len(notes) > 0 {
		ans.Text = strings.Join(notes, "\n>\n") + "\n\n" + ans.Text
	}
	return ans
}

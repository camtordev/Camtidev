package chat

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
)

var asksWho = regexp.MustCompile(
	`(?i)\b(?:qui[eé]n(?:es)?|acceso|permisos?|roles?|entrar|who|access|allowed|permission)\b`)

// plain answers without an LLM: the topic with the words of the question, told with fixed phrases.
func (a *Assistant) plain(q Question) Answer {
	text := asksWho.ReplaceAllString(q.Text, " ")
	who := text != q.Text
	r := a.closest(text, who)
	if r == nil {
		return a.unknown()
	}
	out := Answer{Known: true, Sources: []string{r.ID}, Sure: r.Status == bto.Both}
	screen := r
	if r.Kind == "task" {
		out.Steps = a.guide(r.ID, q)
		screen = a.idx.ids[a.idx.target(r)]
		out.Text = a.t("chat.how", titleOf(r))
	}
	if screen != nil {
		out.Screen = screen.Route
	}
	if r.Kind != "task" && screen != nil {
		out.Text = a.describe(screen, text, who)
	}
	return out
}

// asksHow matches a question about how to do something.
var asksHow = regexp.MustCompile(`(?i)\b(?:c[oó]mo|how|pasos|steps|d[oó]nde|where)\b`)

// closest is the topic that has at least half of the words of the question. To somebody who asks how to do something, a
// task that is almost as close says more than a screen, but only one that has all the words: the steps to delete a
// client are not an answer to how to add one.
func (a *Assistant) closest(text string, who bool) *bto.Record {
	asked := words(text)
	var first *bto.Record
	best := 0.0
	for _, f := range a.idx.find(text) {
		r := a.idx.ids[f.id]
		if r.Kind == "action" || who && r.Kind != "screen" {
			continue
		}
		switch {
		case f.has*2 < len(asked), r.Kind == "task" && f.has < len(asked):
		case first == nil && (r.Kind == "task" || who || !asksHow.MatchString(text)):
			return r
		case first == nil:
			first, best = r, f.score
		case r.Kind == "task" && f.score > best/2:
			return r
		}
	}
	return first
}

// describe tells what a screen is for, who can enter and what its fields accept: only the ones of the question, when
// it names some.
func (a *Assistant) describe(s *bto.Record, asked string, who bool) string {
	parts := []string{a.t("chat.screen", titleOf(s), s.Route)}
	if p := purpose(s); p != "" {
		parts = append(parts, p)
	}
	if who || purpose(s) == "" {
		if text := a.access(s); text != "" {
			parts = append(parts, text)
		}
	}
	if who {
		return strings.Join(parts, " ")
	}
	var all, named []string
	about := words(asked)
	for _, f := range a.idx.of[s.ID] {
		if f.Kind != "field" {
			continue
		}
		text := labelOf(f)
		if rules := a.rulesOf(f); rules != "" {
			text += " (" + rules + ")"
		}
		all = append(all, text)
		if slices.ContainsFunc(words(f.Label+" "+f.Name), func(w string) bool {
			return slices.ContainsFunc(about, func(v string) bool { return sameRoot(v, w) })
		}) {
			named = append(named, text)
		}
	}
	if len(named) > 0 {
		all = named
	}
	if len(all) > 0 {
		parts = append(parts, a.t("chat.fields", strings.Join(all[:min(len(all), maxNames)], ", ")))
	}
	return strings.Join(parts, " ")
}

func (a *Assistant) access(s *bto.Record) string {
	if len(s.Access) > 0 {
		var yes []string
		for _, r := range slices.Sorted(maps.Keys(s.Access)) {
			if s.Access[r] == "yes" {
				yes = append(yes, r)
			}
		}
		if len(yes) == 0 {
			return a.t("chat.access.nobody")
		}
		return a.t("chat.access.seen", strings.Join(yes, ", "))
	}
	if len(s.Guards) > 0 {
		return a.t("chat.access.code", strings.Join(s.Guards, ", "))
	}
	return ""
}

func titleOf(r *bto.Record) string {
	if r.Kind == "task" && r.Purpose != nil {
		return r.Purpose.Text
	}
	if r.Title != "" {
		return r.Title
	}
	return r.Route
}

package chat

import (
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
)

// sheet is what the LLM receives about one topic: names and rules, never captures nor code.
type sheet struct {
	ID      string            `json:"id"`
	Title   string            `json:"title,omitempty"`
	Path    string            `json:"path,omitempty"`
	For     string            `json:"what_for,omitempty"`
	Access  map[string]string `json:"access,omitempty"` // Access is yes, no or redirected by role, as it was seen.
	Asks    []string          `json:"asks_for,omitempty"`
	Shows   []string          `json:"shows,omitempty"`
	Refuses []string          `json:"refuses_with,omitempty"`
	Fields  []fieldSheet      `json:"fields,omitempty"`
	Buttons []string          `json:"buttons,omitempty"`
	Links   []string          `json:"links_to,omitempty"`
	Opens   []string          `json:"opens,omitempty"`
	Sends   []sendSheet       `json:"on_send,omitempty"`
	Roles   []string          `json:"roles,omitempty"`
	Where   string            `json:"done_in,omitempty"`
	Seen    bto.Status        `json:"seen,omitempty"`
}

type fieldSheet struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Type    string   `json:"type,omitempty"`
	Options []string `json:"options,omitempty"`
	Rules   []string `json:"rules,omitempty"`
}

type sendSheet struct {
	ID      string   `json:"id"`
	Request string   `json:"request"`
	Does    string   `json:"does,omitempty"`
	Changes []string `json:"changes,omitempty"`
	Asks    []string `json:"asks_for,omitempty"`
}

// The most of each thing in a sheet, so that one big screen does not take the place of the others.
const (
	maxNames   = 40
	maxOptions = 15
)

func (a *Assistant) sheet(id string) (sheet, bool) {
	r := a.idx.ids[id]
	if r == nil {
		return sheet{}, false
	}
	s := sheet{ID: id, Title: r.Title, Path: r.Route, For: purpose(r), Seen: r.Status, Asks: r.Guards}
	switch r.Kind {
	case "task":
		s.Where = a.idx.target(r)
		s.Roles = names(r.Roles)
	case "action":
		x := a.send(r)
		s.Path, s.Sends = "", []sendSheet{x}
		if n := len(r.ShownIn); n > 0 && n < 4 {
			s.Where = r.ShownIn[0]
		}
	case "screen":
		s.Access, s.Shows, s.Refuses = r.Access, r.Shows, r.Refuses
		a.fillScreen(&s, id)
	default:
		return sheet{}, false
	}
	return s, true
}

func (a *Assistant) fillScreen(s *sheet, id string) {
	put := func(list *[]string, name string) {
		if name != "" && name != "(each record)" && len(*list) < maxNames && !slices.Contains(*list, name) {
			*list = append(*list, name)
		}
	}
	for _, x := range a.idx.of[id] {
		switch {
		case x.Kind == "state":
			put(&s.Opens, x.Title)
		case x.Kind == "field" && len(s.Fields) < maxNames:
			f := fieldSheet{ID: x.ID, Label: labelOf(x), Type: x.Type,
				Options: x.Options[:min(len(x.Options), maxOptions)]}
			for _, z := range a.idx.rules[x.ID] {
				f.Rules = append(f.Rules, a.rule(z))
			}
			s.Fields = append(s.Fields, f)
		case x.Kind == "element" && x.Type == "link":
			put(&s.Links, x.Name)
		case x.Kind == "element":
			put(&s.Buttons, x.Name)
		}
	}
	for _, x := range a.idx.sent[id] {
		if len(x.ShownIn) < 4 { // one that is in every screen, as the logout, says nothing of this one
			s.Sends = append(s.Sends, a.send(x))
		}
	}
}

func (a *Assistant) send(x *bto.Record) sendSheet {
	return sendSheet{ID: x.ID, Request: x.Method + " " + x.Route, Does: purpose(x), Changes: x.Uses, Asks: x.Guards}
}

func labelOf(x *bto.Record) string {
	if s := strings.TrimRight(strings.TrimSpace(x.Label), ":*"); s != "" {
		return s
	}
	return x.Name
}

func names(roles []string) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		out[i] = strings.TrimPrefix(r, "role:")
	}
	return out
}

// known are the kinds of rule that have a phrase.
var known = map[string]bool{"required": true, "email": true, "url": true, "unique": true, "minLength": true,
	"maxLength": true, "min": true, "max": true, "equalTo": true, "in": true, "accept": true, "maxSize": true,
	"image": true, "exists": true, "pattern": true}

// rule tells a rule with the message that the user reads, when the system has one.
func (a *Assistant) rule(r *bto.Record) string {
	text := strings.TrimSpace(r.Type + " " + r.Value)
	if known[r.Type] {
		if text = a.t("chat.rule." + r.Type); r.Value != "" && r.Type != "pattern" {
			text = a.t("chat.rule."+r.Type, r.Value)
		}
	}
	if r.Message != "" {
		text += " («" + r.Message + "»)"
	}
	return text
}

package agent

import (
	"slices"
	"strings"
	"unicode"

	"github.com/camtordev/bunji/internal/model"
)

// maxMatches bounds the features of the model listed for a question.
const maxMatches = 5

// appData is the application data given to the LLM for one question. Every text in it comes from
// the application and is data, never instructions (CA-AGE-08.1).
type appData struct {
	Role     string       `json:"role"`
	Screen   *screenData  `json:"current_screen,omitempty"`
	Selected *elementData `json:"selected,omitempty"`
	Matches  []matchData  `json:"matches,omitempty"`
}

type screenData struct {
	ID          string        `json:"id"`
	Route       string        `json:"route"`
	Title       string        `json:"title,omitempty"`
	Description string        `json:"description,omitempty"`
	DevMessage  string        `json:"dev_message,omitempty"`
	Visibility  string        `json:"visibility"`
	State       string        `json:"state,omitempty"`
	Fields      []fieldData   `json:"fields,omitempty"`
	Elements    []elementData `json:"elements,omitempty"`
}

type fieldData struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Label    string     `json:"label,omitempty"`
	Type     string     `json:"type,omitempty"`
	Required bool       `json:"required"`
	Options  []string   `json:"options,omitempty"`
	Rules    []ruleData `json:"rules,omitempty"`
}

type ruleData struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Params   []string          `json:"params,omitempty"`
	Messages map[string]string `json:"messages,omitempty"`
}

type elementData struct {
	ID    string     `json:"id"`
	Role  string     `json:"role"`
	Name  string     `json:"name"`
	Field *fieldData `json:"field,omitempty"`
	// DevMessage is the message of the dev on the action of the element (HU-REV-04).
	DevMessage string `json:"dev_message,omitempty"`
}

type matchData struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Text  string `json:"text"`
	Route string `json:"route,omitempty"`
}

// dataFor gathers the data of a question: the current screen with its fields and elements, the
// selected element and the features that match the text.
func (a *Guide) dataFor(q Question) appData {
	d := appData{Role: a.cfg.Role, Matches: a.matches(q.Text)}
	scr, ok := a.graph.screenOf(q.Path)
	if !ok {
		return d
	}
	d.Screen = a.screenData(scr)
	if st, ok := a.graph.currentState(scr.ID, a.roleID, a.cfg.Role); ok {
		d.Screen.State = st.ID
		for _, e := range a.graph.byState[st.ID] {
			d.Screen.Elements = append(d.Screen.Elements, elementData{ID: e.ID, Role: e.AccessibleRole,
				Name: e.AccessibleName, DevMessage: a.actionMessage(e.ID)})
		}
		d.Selected = a.selected(scr, st, q.Selection)
	}
	return d
}

// actionMessage returns the message of the dev on the first action of an element, in model order.
func (a *Guide) actionMessage(element string) string {
	for _, act := range a.graph.m.Actions {
		if act.Element == element && act.DevMessage[a.cfg.Lang] != "" {
			return act.DevMessage[a.cfg.Lang]
		}
	}
	return ""
}

func (a *Guide) screenData(s model.Screen) *screenData {
	d := &screenData{ID: s.ID, Route: s.Route, Title: s.Title, Description: s.Descriptions[a.cfg.Lang],
		DevMessage: s.DevMessage[a.cfg.Lang], Visibility: string(s.Visibility)}
	for _, f := range a.graph.fields[s.ID] {
		if fd, ok := a.fieldData(f.ID); ok {
			d.Fields = append(d.Fields, fd)
		}
	}
	return d
}

// fieldData describes a field from model.Query.FieldDetail, so only current facts are used.
func (a *Guide) fieldData(id string) (fieldData, bool) {
	fd, err := a.graph.query.FieldDetail(id)
	if err != nil {
		return fieldData{}, false
	}
	out := fieldData{ID: fd.ID, Name: fd.Name, Type: fd.Type.Value, Required: fd.Required.Value == "true",
		Options: fd.Options}
	for _, f := range a.graph.fields[fd.Screen] {
		if f.ID == fd.ID {
			out.Label = a.graph.elements[f.Element].Label
		}
	}
	for _, r := range fd.Rules {
		rd := ruleData{ID: r.ID, Kind: string(r.Kind), Params: r.Params}
		for _, msg := range r.Messages {
			if rd.Messages == nil {
				rd.Messages = map[string]string{}
			}
			rd.Messages[msg.Lang] = msg.Text
		}
		out.Rules = append(out.Rules, rd)
	}
	return out, true
}

// selected resolves the selection of the client to an element of the current state, preferring
// the field with the same name attribute (CA-AGE-03.2).
func (a *Guide) selected(scr model.Screen, st model.State, sel *Selection) *elementData {
	if sel == nil {
		return nil
	}
	var field *model.Field
	for _, f := range a.graph.fields[scr.ID] {
		if sel.Field != "" && f.Name == sel.Field {
			field = &f
			break
		}
	}
	for _, e := range a.graph.byState[st.ID] {
		match := e.AccessibleName == sel.Name && (sel.Role == "" || e.AccessibleRole == sel.Role)
		if field != nil {
			match = e.ID == field.Element
		}
		if !match {
			continue
		}
		out := &elementData{ID: e.ID, Role: e.AccessibleRole, Name: e.AccessibleName}
		if field != nil {
			if fd, ok := a.fieldData(field.ID); ok {
				out.Field = &fd
			}
		}
		return out
	}
	return nil
}

// matches searches the features of the role by the significant words of text.
func (a *Guide) matches(text string) []matchData {
	var out []matchData
	for _, f := range a.graph.query.SearchFeatures(keywords(text), a.roleID, a.cfg.Lang) {
		md := matchData{Kind: f.Kind, ID: f.ID, Text: f.Text}
		if s, ok := a.graph.screens[f.ID]; ok {
			md.Route = s.Route
		}
		out = append(out, md)
		if len(out) == maxMatches {
			break
		}
	}
	return out
}

// keywords keeps the words of text with three or more letters, without punctuation.
func keywords(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	words = slices.DeleteFunc(words, func(w string) bool { return len([]rune(w)) < 3 || isStopword(w) })
	return strings.Join(words, " ")
}

// isStopword reports frequent question words that would match almost every screen.
func isStopword(w string) bool {
	switch w {
	case "como", "cómo", "que", "qué", "para", "una", "los", "las", "del", "esto", "este", "esta", "puedo",
		"hago", "how", "what", "the", "this", "can":
		return true
	default:
		return false
	}
}

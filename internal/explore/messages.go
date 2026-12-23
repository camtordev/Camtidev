package explore

import (
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// emailPattern finds the email addresses an application shows; the first one in order probes the
// unique rule of email fields.
var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)

// ProbeMessage is an error message shown after a probe, associated to its field (CA-EXP-03.2).
type ProbeMessage struct {
	Field string `json:"field"`
	// Rule is the rule the probe put to the test on that field or, when it tested none, the one the message
	// names; empty when it names none.
	Rule string `json:"rule,omitempty"`
	Text string `json:"text"`
}

// newMessages returns the messages on the fields of f after a probe that were not there before it.
// The browser associates a message to its field by aria-errormessage, aria-describedby or an alert
// in the container of the field. A field without one takes the error of the list above the form that starts with its
// name.
func newMessages(before, after Page, f form, expect map[string]ruleProbe) []ProbeMessage {
	shown := map[string]string{}
	for _, e := range before.Elements {
		if e.Field != "" && e.Message != "" {
			shown[e.Field] = e.Message
		}
	}
	var fresh []string
	for _, t := range after.Text {
		if !slices.Contains(before.Text, t) {
			fresh = append(fresh, t)
		}
	}
	var out []ProbeMessage
	for _, e := range after.Elements {
		if e.Message == "" && e.Field != "" {
			e.Message = listedMessage(e, fresh)
		}
		if e.Message == "" || e.Message == shown[e.Field] || !slices.ContainsFunc(f.fields, sameField(e)) {
			continue
		}
		m := ProbeMessage{Field: e.Field, Text: e.Message}
		if rp, ok := expect[e.Field]; ok {
			m.Rule = string(rp.kind)
		} else if named := rulesIn(e.Message); len(named) > 0 {
			m.Rule = string(named[0].kind)
		}
		out = append(out, m)
	}
	return out
}

func sameField(e Element) func(Element) bool {
	return func(x Element) bool { return x.Field == e.Field }
}

// fallbackLanguage is the language of a message when neither the page nor the project says one.
const fallbackLanguage = "en"

// language returns the primary language subtag of a page; when no page declares a valid one, the language of the
// project, and English without one. The model takes only two-letter codes, so "und" or an attribute such as
// lang="english" never reaches it.
func language(project string, pages ...Page) string {
	for _, p := range pages {
		lang, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(p.Lang)), "-")
		if twoLetters(lang) {
			return lang
		}
	}
	if lang, _, _ := strings.Cut(strings.ToLower(project), "-"); twoLetters(lang) {
		return lang
	}
	return fallbackLanguage
}

func twoLetters(s string) bool {
	return len(s) == 2 && s[0] >= 'a' && s[0] <= 'z' && s[1] >= 'a' && s[1] <= 'z'
}

// probeClaims turns the messages of a probe into facts of the fields: the rule observed and its
// real message in the language of the page (CA-EXP-03.3). An empty submission that the server
// accepts is a fact that its fields are not required. The model raises the confidence of a fact
// that the analysis states too, and records a discrepancy when they differ.
func (r *run) probeClaims(f form, kind probeKind, msgs []ProbeMessage, expect map[string]ruleProbe,
	accepted bool, lang string, ev ...model.Evidence) {
	screen := r.rec.screen(f.route).id
	for _, m := range msgs {
		tested, ok := expect[m.Field]
		id := model.FieldID(screen, m.Field)
		for _, rp := range provenRules(m.Text, tested, ok) {
			r.rec.claim(id, "rule:"+string(rp.kind), rp.param, ev...)
			r.rec.claim(id, "message:"+string(rp.kind)+":"+lang, m.Text, ev...)
		}
	}
	if kind == probeEmpty && accepted {
		for _, e := range f.fields {
			r.rec.claim(model.FieldID(screen, e.Field), "required", "false", ev...)
		}
	}
}

// noteEmails keeps the first email address, in order, that the application shows; the logins of
// the roles are left out, since they are users, not records of the forms.
func (r *run) noteEmails(p Page) {
	for _, text := range p.Text {
		for _, m := range emailPattern.FindAllString(text, -1) {
			if slices.ContainsFunc(r.roles, func(role Role) bool { return strings.EqualFold(role.Login, m) }) {
				continue
			}
			if r.seenEmail == "" || m < r.seenEmail {
				r.seenEmail = m
			}
		}
	}
}

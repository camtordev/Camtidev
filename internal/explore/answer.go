package explore

import (
	"cmp"
	"slices"
)

// maxAnswer is how many texts of an answer are kept.
const maxAnswer = 6

// answerOf returns what a page says after a form was sent: the messages on its fields and the new texts.
func answerOf(before, after Page, f form) []string {
	var out []string
	for _, m := range newMessages(before, after, f, nil) {
		out = append(out, m.Field+": "+m.Text)
	}
	for _, e := range after.Elements {
		if e.Validation != "" && slices.ContainsFunc(f.fields, sameField(e)) {
			out = append(out, cmp.Or(e.Field, e.Label)+": "+e.Validation)
		}
	}
	for _, t := range after.Text {
		if !slices.Contains(before.Text, t) && len(t) < 160 {
			out = append(out, t)
		}
	}
	return out[:min(len(out), maxAnswer)]
}

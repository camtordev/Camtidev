package explore

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/llm"
)

// maxRepairs is how many times the values of a form are changed after its answer.
const maxRepairs = 4

// repairProbe looks for values that the application takes when it refused the valid ones of f. The answer guides the
// search: each field with a message gets its next form of value, a shorter text, a number, a date, and the ones without
// a message keep theirs. It asks no model and does not read what the message means, in any language, but for its
// numbers. What an accepted form shows, and the rules that are only checked after the others, are found behind it.
func (r *run) repairProbe(ctx context.Context, tab Tab, f form, valid map[string]string, tier llm.Tier,
	rec ProbeRecord) error {
	tried := map[string][]string{}
	for range maxRepairs {
		next, changed := r.repaired(f, valid, rec.Messages, tried)
		if rec.Accepted || rec.mute || !changed || r.limit() != "" {
			return nil
		}
		valid = next
		var err error
		if rec, err = r.submitProbe(ctx, tab, f, probeValid, valid, tier); err != nil {
			return err
		}
	}
	return nil
}

// repaired returns the values with another one for each field that the application complains about, and whether there
// was any left to try.
func (r *run) repaired(f form, valid map[string]string, msgs []ProbeMessage, tried map[string][]string) (
	map[string]string, bool) {
	out, changed := maps.Clone(valid), false
	for _, e := range f.fields {
		i := slices.IndexFunc(msgs, func(m ProbeMessage) bool { return m.Field == e.Field })
		if i < 0 || e.Tag == "select" || e.isPassword() || uniqueMessage.MatchString(msgs[i].Text) {
			continue // a value that somebody else has is of the right form
		}
		if slices.ContainsFunc(f.empty, func(m ProbeMessage) bool {
			return m.Field == e.Field && m.Text == msgs[i].Text
		}) {
			continue // it says the same without a value, as "you may not do this"
		}
		tried[e.Field] = append(tried[e.Field], out[e.Field])
		for _, v := range r.otherValues(e, out[e.Field], msgs[i].Text) {
			if !slices.Contains(tried[e.Field], v) {
				out[e.Field], changed = v, true
				break
			}
		}
	}
	return out, changed
}

// otherValues returns the forms that a value of e may take, the likeliest first: the ones with the size that the
// message says, and then the common ones.
func (r *run) otherValues(e Element, value, text string) []string {
	switch e.Type {
	case "email":
		var out []string
		for _, role := range r.roles { // the address of somebody who exists
			if strings.Contains(role.Login, "@") {
				out = append(out, role.Login)
			}
		}
		return out
	case "number", "range":
		return []string{"1", "10", "100", "0", "1000"}
	case "date":
		return []string{"2035-01-15", "2001-01-15"}
	case "datetime-local":
		return []string{"2035-01-15T10:00", "2001-01-15T10:00"}
	}
	if !freeText(e) && e.Type != "tel" {
		return nil
	}
	var out []string
	if n := sizeIn(text, len([]rune(value))); n > 0 {
		out = append(out, sized(value, n), sized("", n), strings.Repeat("A", n))
	}
	return append(out, "5", "3001234567", "prueba", "2035-01-15", "#336699", "https://example.com", "PRUEBA")
}

// sizeIn returns the first number of a message that can be the size of a value and is not the size that it has; 0 for
// none.
func sizeIn(text string, has int) int {
	for _, m := range numberInText.FindAllString(text, -1) {
		if n, err := strconv.Atoi(m); err == nil && n > 0 && n != has && n < serverLengthProbe {
			return n
		}
	}
	return 0
}

// sized cuts or completes a value to n characters; without a value it is a number with n digits.
func sized(value string, n int) string {
	runes := []rune(value)
	switch {
	case len(runes) > n:
		return strings.TrimSpace(string(runes[:n]))
	case value == "":
		return ("3" + strings.Repeat("0123456789", n/10+1))[:n]
	}
	return value + strings.Repeat("a", n-len(runes))
}

package bto

import (
	"fmt"
	"slices"
	"strings"
)

// Validate returns every problem of the brain; none means that it is valid.
func Validate(b *Brain) []string {
	var out []string
	ids := b.ByID()
	if len(ids) != len(b.Records) {
		out = append(out, "there are repeated IDs")
	}
	for _, r := range b.Records {
		out = append(out, checkRecord(b, ids, r)...)
	}
	return out
}

func checkRecord(b *Brain, ids map[string]*Record, r Record) []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, r.ID+": "+fmt.Sprintf(format, a...)) }
	if !slices.Contains(Kinds, r.Kind) {
		bad("unknown kind %q", r.Kind)
	}
	if !slices.Contains([]Status{Both, Code, App, AI, Conflict}, r.Status) {
		bad("unknown status %q", r.Status)
	}
	if len(r.Src) == 0 {
		bad("it has no source")
	}
	for _, s := range r.Src {
		if _, ok := b.Captures[s.Capture]; s.Capture != "" && !ok {
			bad("capture %s is missing", s.Capture)
		}
	}
	refs := append([]string{r.Screen, r.State, r.GoesTo, r.Field, r.OpenedBy}, r.ShownIn...)
	for _, ref := range append(append(refs, r.Roles...), r.Fills...) {
		if ref != "" && ids[ref] == nil {
			bad("%s does not exist", ref)
		}
	}
	if r.Kind == "task" {
		out = append(out, CheckTask(ids, r)...)
	}
	return out
}

// CheckTask walks a task over the map: every step must exist, be on the screen where the previous one led and be
// visible to the role. A task that fails is an invention of the LLM and never reaches the brain.
func CheckTask(ids map[string]*Record, t Record) []string {
	var out []string
	here := ""
	if len(t.Steps) == 0 {
		return []string{t.ID + ": it has no steps"}
	}
	for i, s := range t.Steps {
		x := ids[s.On]
		if x == nil || (x.Kind != "element" && x.Kind != "field") {
			out = append(out, fmt.Sprintf("%s: step %d: %s does not exist", t.ID, i+1, s.On))
			continue
		}
		if here != "" && x.Screen != here {
			out = append(out, fmt.Sprintf("%s: step %d: %s is not on %s", t.ID, i+1, s.On, here))
		}
		if x.Kind == "element" && t.Role != "" && !slices.Contains(x.Roles, t.Role) {
			out = append(out, fmt.Sprintf("%s: step %d: %s cannot see %s", t.ID, i+1, t.Role, s.On))
		}
		here = x.Screen
		if x.GoesTo != "" {
			here = x.GoesTo
		}
		if x.Submits != "" {
			here = "" // After a submission the next screen is known only by running it.
		}
	}
	return out
}

// Slug makes the readable part of an ID safe for a file name.
func Slug(s string) string {
	f := func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}
	parts := strings.FieldsFunc(strings.Map(f, strings.ToLower(s)), func(r rune) bool { return r == '-' })
	return strings.Join(parts, "-")
}

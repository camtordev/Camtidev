package explore

import (
	"context"
	"slices"
	"strconv"

	"github.com/camtordev/bunji/internal/model"
)

// mostVaried is the largest form whose fields are changed one by one.
const mostVaried = 10

// findUnique finds the field that cannot be repeated when the server refused the same form twice without naming it. It
// sends the form again with only one field changed, each time another: when a single one makes the server take it, that
// is the one. When several do, as in a form that says "nothing changed", none is unique.
func (r *run) findUnique(ctx context.Context, tab Tab, f form, fills []Fill, refused ProbeRecord) error {
	if len(f.fields) > mostVaried {
		return nil
	}
	var taken []string
	for _, e := range f.fields {
		i := slices.IndexFunc(fills, func(x Fill) bool { return x.Selector == e.Selector })
		if i < 0 || e.Tag == "select" || e.isPassword() {
			continue
		}
		value, ok := anotherValue(e, fills[i].Value)
		if !ok || r.limit() != "" {
			continue
		}
		varied := slices.Clone(fills)
		varied[i].Value = value
		switch ok, err := r.takes(ctx, tab, f, varied, refused.Says); {
		case err != nil:
			return err
		case ok:
			taken = append(taken, e.Field)
		}
	}
	if len(taken) == 1 {
		id := model.FieldID(r.rec.screen(f.route).id, taken[0])
		ev := screenshotEvidence(refused.State)
		r.rec.claim(id, "rule:"+string(model.RuleUnique), "", ev)
		r.rec.claim(id, "message:"+string(model.RuleUnique)+":"+language(r.in.Language), refused.Says[0], ev)
	}
	return nil
}

// takes sends a form and reports whether the server takes it, which is when it stops saying the refusal.
func (r *run) takes(ctx context.Context, tab Tab, f form, fills []Fill, refusal []string) (bool, error) {
	if _, err := r.openForm(ctx, tab, f); err != nil {
		return false, err
	}
	if f.opener != "" {
		if _, err := tab.Click(ctx, f.opener); err != nil {
			return false, nil
		}
	}
	after, err := tab.Probe(ctx, fills, f.submit.Selector)
	return err == nil && after.Status > 0 && after.Status < 400 && !says(after, refusal), nil
}

// says reports whether a page has one of the texts.
func says(p Page, texts []string) bool {
	return slices.ContainsFunc(p.Text, func(t string) bool { return slices.Contains(texts, oneLine(t)) })
}

// anotherValue returns a value as good as the given one and different.
func anotherValue(e Element, value string) (string, bool) {
	if value == "" {
		return "", false
	}
	switch e.Type {
	case "email":
		return "otro." + value, true
	case "number", "range":
		n, err := strconv.ParseFloat(value, 64)
		return formatNumber(n + 1), err == nil
	case "", "text", "search", "tel", "textarea":
		if n, err := strconv.Atoi(value); err == nil {
			return strconv.Itoa(n + 1), true
		}
		text := []rune(value)
		return string(text[:len(text)-1]) + "x", true
	}
	return "", false
}

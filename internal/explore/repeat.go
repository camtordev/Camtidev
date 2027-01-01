package explore

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
)

// sendTwice sends once more, without a change, the form that the server just took. When it refuses the second one, what
// it says is what cannot be repeated: a name, an email or a room on the same dates. No code nor name of a field has to
// be understood, so it is the same for every system.
func (r *run) sendTwice(ctx context.Context, tab Tab, f form, fills []Fill, tier llm.Tier, first Page) error {
	if !r.in.Forms || f.guarded() && f.risksSession() || r.limit() != "" {
		return nil
	}
	before, err := r.openForm(ctx, tab, f)
	if err != nil {
		return err
	}
	if f.opener != "" {
		if before, err = tab.Click(ctx, f.opener); err != nil {
			return nil // the form is not there any more, so nothing can be learnt of it
		}
	}
	after, err := tab.Probe(ctx, fills, f.submit.Selector)
	if err != nil || before.TimedOut {
		return nil
	}
	rec := r.recordProbe(f, probeAgainSame, tier, before, after, map[string]ruleProbe{})
	before.Text = append(slices.Clone(before.Text), first.Text...) // what the first one said is not a refusal
	r.noteSays(&rec, f, before, after)
	if len(rec.Messages) == 0 && len(rec.Says) > 0 && rec.Landed == f.route {
		return r.findUnique(ctx, tab, f, fills, rec)
	}
	return nil
}

// oneByOne finds every field that a form needs when the server names only the first one that is missing: what it asked
// for is given and the rest stays empty, again and again, until it asks for nothing more. Each step gives one more
// field, so it always ends, and a submission that is refused writes nothing.
func (r *run) oneByOne(ctx context.Context, tab Tab, f form, valid map[string]string, tier llm.Tier) error {
	if !r.in.Forms || len(f.empty) == len(f.fields) {
		return nil
	}
	given := map[string]bool{}
	for asked := f.empty; give(asked, valid, given) && len(given) < len(f.fields) && r.limit() == ""; {
		before, err := r.openForm(ctx, tab, f)
		if err != nil {
			return err
		}
		if f.opener != "" {
			if before, err = tab.Click(ctx, f.opener); err != nil {
				return nil
			}
		}
		fills, expect := partialFills(f, valid, given)
		after, err := tab.Probe(ctx, fills, f.submit.Selector)
		if err != nil {
			return nil
		}
		asked = r.recordProbe(f, probePartial, tier, before, after, expect).Messages
	}
	return nil
}

// give marks the fields that the server asked for, and reports whether there is a new one.
func give(asked []ProbeMessage, valid map[string]string, given map[string]bool) bool {
	more := false
	for _, m := range asked {
		if valid[m.Field] != "" && !given[m.Field] {
			given[m.Field], more = true, true
		}
	}
	return more
}

// partialFills writes only the given fields; the others, empty, put to the test that they are needed.
func partialFills(f form, valid map[string]string, given map[string]bool) ([]Fill, map[string]ruleProbe) {
	fills, expect := make([]Fill, 0, len(f.fields)), map[string]ruleProbe{}
	for _, e := range f.fields {
		if given[e.Field] {
			fills = append(fills, Fill{Selector: e.Selector, Value: valid[e.Field], Choose: e.Tag == "select"})
			continue
		}
		fills = append(fills, Fill{Selector: e.Selector})
		expect[e.Field] = ruleProbe{kind: model.RuleRequired}
	}
	return fills, expect
}

// withFiles puts a file in the inputs of f: one of a type that no system expects in the invalid submission, so that it
// says which ones it takes, and a good one in the valid one.
func withFiles(f form, kind probeKind, fills []Fill) []Fill {
	for _, e := range f.files {
		fills = slices.DeleteFunc(fills, func(x Fill) bool { return x.Selector == e.Selector })
		switch kind {
		case probeInvalid:
			fills = append(fills, Fill{Selector: e.Selector, Value: WrongFile, Choose: true})
		case probeValid:
			fills = append(fills, Fill{Selector: e.Selector, Choose: true})
		}
	}
	return fills
}

// filesOf returns the inputs of a file of a form.
func (r *run) filesOf(elements []Element, sel string) []Element {
	var out []Element
	for _, e := range elements {
		if r.in.Forms && e.Type == "file" && e.Form == sel && e.Selector != "" {
			out = append(out, e)
		}
	}
	return out
}

// teaches reports whether a form was not seen yet and has something to fill.
func (r *run) teaches(f form) bool {
	return len(f.fields)+len(f.files) > 0 && !r.formSeen[f.key()] && !r.formSeen[f.rowKey()]
}

// WrongFile is the value of a Fill that writes a file of an unknown type.
const WrongFile = "wrong"

// openForm opens the page of a form. When it shows a login instead, the session of the role ended, as when a submission
// closes it, and is opened again: without it, every form that follows would be lost.
func (r *run) openForm(ctx context.Context, tab Tab, f form) (Page, error) {
	page, err := r.open(ctx, tab, r.base.String()+f.path)
	if err == nil && page.hasPassword() && r.data.pattern(pathOf(page.URL)) != f.route && r.loggedIn(f.role) {
		if _, err = r.relogin(ctx, tab, f.role); err != nil {
			return Page{}, err
		}
		page, err = r.open(ctx, tab, r.base.String()+f.path)
	}
	if err != nil {
		return Page{}, fmt.Errorf("%w: reload %s: %w", ErrBrowser, f.path, err)
	}
	r.report.Visits++
	return page, nil
}

// The texts that can be a message: neither a word nor a paragraph.
const (
	shortestSaying = 8
	longestSaying  = 180
	mostSayings    = 4
)

// noteSays keeps the texts that a submission made appear, when they are not the ones of a field. A login says nothing
// of the form: the session ended.
func (r *run) noteSays(rec *ProbeRecord, f form, before, after Page) {
	if !r.in.Forms || after.Status >= 500 || after.TimedOut {
		return
	}
	rec.Landed = r.data.pattern(pathOf(after.URL))
	if rec.Landed != f.route && after.hasPassword() {
		return
	}
	was := map[string]bool{}
	for _, t := range before.Text {
		was[oneLine(t)] = true
	}
	for _, t := range after.Text {
		t = oneLine(t)
		if len(rec.Says) == mostSayings {
			break
		}
		ofField := slices.ContainsFunc(rec.Messages, func(m ProbeMessage) bool { return strings.Contains(t, m.Text) })
		if isSaying(t) && !was[t] && !ofField && !slices.Contains(rec.Says, t) {
			rec.Says = append(rec.Says, t)
		}
	}
	if n := len(r.report.Probes); n > 0 {
		r.report.Probes[n-1].Says, r.report.Probes[n-1].Landed = rec.Says, rec.Landed
	}
}

func oneLine(t string) string { return strings.Join(strings.Fields(t), " ") }

func isSaying(t string) bool {
	return len(t) >= shortestSaying && len(t) <= longestSaying && strings.Contains(t, " ") &&
		strings.IndexFunc(t, unicode.IsLetter) >= 0
}

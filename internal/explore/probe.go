package explore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
)

// StopBudget means the token budget of the stage was reached (CA-EXP-07.3).
const StopBudget = "budget"

// ProbeRecord is one submission of a form made to learn its validations (HU-EXP-03).
type ProbeRecord struct {
	Role  string `json:"role"`
	Route string `json:"route"`
	// Form is the selector of the submit button.
	Form string `json:"form"`
	// Kind is empty, invalid, boundary or valid.
	Kind string `json:"kind"`
	// Status is the status of the main response.
	Status int `json:"status"`
	// Accepted is true when the server took the submission without errors.
	Accepted bool           `json:"accepted"`
	Messages []ProbeMessage `json:"messages,omitempty"`
	// State is the state shown after the submission.
	State string `json:"state"`
	// Tier is the model that filled the valid values; empty for the defaults.
	Tier llm.Tier `json:"tier,omitempty"`
	// Says are the texts that the submission made appear and that belong to no field, and Landed the route of the page
	// that had them (Input.Forms).
	Says   []string `json:"says,omitempty"`
	Landed string   `json:"landed,omitempty"`
	// mute says that the submission sent nothing and showed nothing.
	mute bool
}

// PendingForm is a form left without probes because a limit cut the run.
type PendingForm struct {
	Role  string `json:"role"`
	Route string `json:"route"`
	Form  string `json:"form"`
}

// errProbe marks a form the browser could not submit; the run goes on with the next form.
var errProbe = errors.New("explore: probe failed")

// probeForms probes the forms found and not yet probed, in the order they were found.
func (r *run) probeForms(ctx context.Context) error {
	for r.formsDone < len(r.forms) && !r.crowded() && !r.pagesWait() {
		if err := r.probeNext(ctx); err != nil {
			return err
		}
	}
	return nil
}

// probeNext probes the next form found.
func (r *run) probeNext(ctx context.Context) error {
	f := r.forms[r.formsDone]
	r.formsDone++
	if r.report.Stopped != "" {
		r.pendForm(f)
		return nil
	}
	tab, ok := r.tabs[f.role]
	if !ok || r.ofVisitor(f) {
		return nil
	}
	if err := r.probeForm(ctx, tab, f); err != nil && !errors.Is(err, errProbe) {
		return err
	} else if err != nil {
		r.c.deps.Logger.InfoContext(ctx, "a form could not be sent", "role", f.role, "route", f.route, "error", err)
	}
	return nil
}

// probeForm submits f four times, reloading the form before each one: empty, with invalid values
// for its types, with values past its limits and with valid values (CA-EXP-03.1). What an equal form already proved is
// not asked again (reuse.go).
func (r *run) probeForm(ctx context.Context, tab Tab, f form) error {
	if r.copyProbes(f) {
		return nil
	}
	valid, tier, err := r.formValues(ctx, f, llm.TierFast)
	if errors.Is(err, llm.ErrBudgetExceeded) {
		r.report.Stopped = StopBudget
		r.pendForm(f)
		return nil
	}
	claims, probes := len(r.rec.claims), len(r.report.Probes)
	kinds, whole := f.kinds(), true
	for len(kinds) > 0 {
		kind := kinds[0]
		kinds = kinds[1:]
		if reason := r.limit(); reason != "" {
			r.report.Stopped = reason
			r.pendForm(f)
			return nil
		}
		rec, err := r.submitProbe(ctx, tab, f, kind, valid, tier)
		if err != nil {
			return err
		}
		if kind == probeEmpty {
			f.empty = rec.Messages
			if r.saysNoMore(f, rec) {
				kinds, whole = f.onlyValid(), false
			}
		}
		if kind == probeValid && !rec.Accepted && !rec.mute {
			if err := r.probeAgain(ctx, tab, f, valid, tier, rec); err != nil {
				return err
			}
		}
	}
	if err := r.oneByOne(ctx, tab, f, valid, tier); err != nil {
		return err
	}
	if whole {
		r.remember(f, claims, probes)
	}
	return nil
}

// saysNoMore reports whether, after the empty submission, the invalid ones would teach nothing: an equal form already
// gave the same answer, or the button does not send the form, as one that sorts a list.
func (r *run) saysNoMore(f form, rec ProbeRecord) bool {
	p, same := r.sameAnswer(f, rec)
	if same {
		r.reuse(f, p, []probeKind{probeInvalid, probeBoundary})
	}
	return same || rec.mute
}

// probeAgain submits f once more with the values of the strong model, when the server rejected the valid values of the
// fast one (CA-EXP-07.2), and then looks for the ones that it takes in its answers (repair.go).
func (r *run) probeAgain(ctx context.Context, tab Tab, f form, valid map[string]string, tier llm.Tier,
	rec ProbeRecord) error {
	if tier == llm.TierFast {
		var err error
		valid, tier, err = r.formValues(ctx, f, llm.TierStrong)
		if errors.Is(err, llm.ErrBudgetExceeded) {
			r.report.Stopped = StopBudget
			return nil
		}
		if rec, err = r.submitProbe(ctx, tab, f, probeValid, valid, tier); err != nil {
			return err
		}
	}
	return r.repairProbe(ctx, tab, f, valid, tier, rec)
}

// submitProbe reloads the form, fills it for kind and submits it.
func (r *run) submitProbe(ctx context.Context, tab Tab, f form, kind probeKind, valid map[string]string,
	tier llm.Tier) (ProbeRecord, error) {
	if err := r.awake(ctx, tab, f.role); err != nil {
		return ProbeRecord{}, err
	}
	before, err := r.openForm(ctx, tab, f)
	if err != nil {
		return ProbeRecord{}, err
	}
	if before.TimedOut {
		return ProbeRecord{}, fmt.Errorf("%w: %s did not load", errProbe, f.path)
	}
	if f.opener != "" {
		if before, err = tab.Click(ctx, f.opener); err != nil {
			return ProbeRecord{}, fmt.Errorf("%w: open the form of %s: %w", errProbe, f.route, err)
		}
	}
	valid = r.unsent(f, valid)
	fills, expect := probeFills(kind, f, valid, r.takenEmail(f.route))
	fills = r.ownPassword(f, kind, fills)
	fills = withFiles(f, kind, fills)
	after, err := tab.Probe(ctx, fills, f.submit.Selector)
	if err != nil {
		return ProbeRecord{}, fmt.Errorf("%w: %s %s: %w", errProbe, f.route, f.submit.Selector, err)
	}
	r.learnNames(f.route, f.fields, fills, after.Requests)
	rec := r.recordProbe(f, kind, tier, before, after, expect)
	r.noteSays(&rec, f, before, after)
	if kind == probeValid {
		r.noteSignUp(f, after)
		if rec.Accepted {
			r.noteSent(f, valid)
			r.noteOwn(f, after)
			if err := r.sendTwice(ctx, tab, f, fills, tier, after); err != nil {
				return rec, err
			}
		}
	}
	return rec, r.undo(ctx, f, rec)
}

// recordProbe records what a submission showed: the state after it, the transition from the form, the
// requests, the messages of the fields and the facts they prove, with the screenshot and the
// response of the server as evidence (CA-EXP-03.2).
func (r *run) recordProbe(f form, kind probeKind, tier llm.Tier, before, after Page,
	expect map[string]ruleProbe) ProbeRecord {
	key := f.action + " probe " + string(kind) + " " + string(tier)
	reqs := r.rec.requests(f.role, key, after.Requests)
	main := r.mainEvidence(f.role, key, after, reqs)
	msgs := r.refusals(f, after, newMessages(before, after, f, expect), expect)
	rec := ProbeRecord{Role: f.role, Route: f.route, Form: f.submit.Selector, Kind: string(kind),
		Status: after.Status, Messages: msgs, Tier: tier}
	rec.Accepted = len(msgs) == 0 && after.Status > 0 && after.Status < 400 && !after.TimedOut
	rec.State = r.probeState(f, after, msgs)
	rec.mute = len(msgs) == 0 && !after.TimedOut && !after.answered() && r.data.pattern(pathOf(after.URL)) == f.route
	result := model.ResultSuccess
	switch {
	case after.Status >= 500:
		result = model.ResultServerError
	case !rec.Accepted:
		result = model.ResultValidationError
	}
	t := model.Transition{From: f.state, Action: f.action, To: rec.State, Role: r.rec.roles[f.role], Result: result}
	t.ID = model.TransitionID(t.From, t.Action, t.To, t.Role)
	r.rec.transitions[t.ID] = t
	if kind == probeValid && rec.Accepted {
		r.actionRequests(f.role, f.action, after, reqs) // the valid submission is a normal action
	} else {
		// The action has the error, not the screen that offers it (CA-EXP-05.1): the page of the form loads and its
		// fields are right, and an error of the screen would hide them all.
		r.actionFailed(f.action, after, main)
	}
	lang := language(r.in.Language, after, before)
	r.probeClaims(f, kind, msgs, expect, rec.Accepted, lang, screenshotEvidence(rec.State), main)
	r.report.Probes = append(r.report.Probes, rec)
	return rec
}

// probeState records the state shown after a submission; a server error or a development tool shows no state of the
// system, so the form stays where it was. Error messages on the form make a state
// of its own, one per set of fields with messages; a page of another route is recorded as a state
// of that route, which becomes a known route to visit.
func (r *run) probeState(f form, after Page, msgs []ProbeMessage) string {
	if after.Status >= 500 || devTool.MatchString(pathOf(after.URL)) {
		return f.state
	}
	route := f.route
	// A form that comes back with its errors in the answer to the POST is still its page, whatever address the POST
	// has.
	returned := len(msgs) > 0 && answersPost(after)
	if p := r.data.pattern(pathOf(after.URL)); after.URL != "" && p != "" && !returned {
		route = p
	}
	if route != f.route || len(msgs) == 0 {
		if _, ok := r.known[route]; !ok && !r.skip(route) {
			r.known[route] = &knownRoute{sample: pathOf(after.URL), linked: true}
		}
		if route != f.route {
			r.learnUse(route, after)
		}
		id, _, _ := r.rec.state(f.role, route, after)
		return id
	}
	fields := make([]string, 0, len(msgs))
	for _, m := range msgs {
		fields = append(fields, m.Field)
	}
	slices.Sort(fields)
	scr := r.rec.screen(route)
	fp := sha256Hex([]byte(after.Fingerprint + "\x1fprobe\x1f" + strings.Join(fields, ",")))
	id, isNew := r.rec.addState(scr, model.StatePage, fp, after)
	if isNew {
		r.rec.claim(id, "observed_by:"+f.role, "true", screenshotEvidence(id))
		r.rec.elementsOf(id, scr, after.Elements)
	}
	return id
}

// answered reports whether an action asked the server for something of the system: a page, or a call of its scripts.
func (p Page) answered() bool {
	return slices.ContainsFunc(p.Requests, func(q Request) bool {
		return slices.Contains([]string{"Document", "XHR", "Fetch"}, q.Type) && !isExternal(q.URL)
	})
}

// answersPost reports whether the page is the answer to a POST, without a redirect to another one.
func answersPost(p Page) bool {
	method := ""
	for _, q := range p.Requests {
		if q.Type == "Document" {
			method = q.Method
		}
	}
	return method == http.MethodPost
}

// pendForm records a form left without probes.
func (r *run) pendForm(f form) {
	r.report.PendingForms = append(r.report.PendingForms, PendingForm{Role: f.role, Route: f.route,
		Form: f.submit.Selector})
}

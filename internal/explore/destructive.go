package explore

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/model"
)

// Why an action is destructive (CA-EXP-04.1).
const (
	TriggerName    = "name"    // TriggerName is a name such as eliminar, anular or delete.
	TriggerAddress = "address" // TriggerAddress is a link to an address such as /items/5/delete.
	TriggerDelete  = "delete"  // TriggerDelete is a DELETE request sent by the action.
	TriggerDialog  = "dialog"  // TriggerDialog is a JavaScript confirmation dialog opened by the action.
)

// When a database reset happens, around a destructive action.
const (
	ResetBefore = "before"
	ResetAfter  = "after"
)

// confirmName matches the button that confirms an action inside a page dialog.
var confirmName = regexp.MustCompile(`(?i)^(s[ií]|aceptar|confirmar|ok|yes|confirm)\b|` + destructiveWords)

// DestructiveRecord is a destructive action found by the exploration and what was done with it.
type DestructiveRecord struct {
	Role     string `json:"role"`
	Route    string `json:"route"`
	State    string `json:"state"`
	Action   string `json:"action"`
	Name     string `json:"name"`
	Trigger  string `json:"trigger"`
	Executed bool   `json:"executed"`
	// Reason says why the action was not executed, or that it ran before it was known as destructive.
	Reason string `json:"reason,omitempty"`
}

// ResetRecord is one reset of the database to the template data, in order (CA-EXP-04.1).
type ResetRecord struct {
	Seq    int    `json:"seq"`
	Role   string `json:"role"`
	Action string `json:"action"`
	When   string `json:"when"`
}

// destructive is a destructive action to run in its own phase, with what reaches it: the page at
// path and, for an element inside a dialog or menu, the click that opens it.
type destructive struct {
	role, route, path, state, opener, action, trigger string
	element                                           Element
}

// collectDestructive records the destructive actions among the elements of a state for the
// destructive phase. A logout and the elements of a login page are left alone.
func (r *run) collectDestructive(role, route, path, state, opener string, page Page) {
	if page.hasPassword() {
		return
	}
	ordinals := map[[2]string]int{}
	for _, e := range page.Elements {
		k := [2]string{e.Role, e.Name}
		ord := ordinals[k]
		ordinals[k] = ord + 1
		link, deletes := r.rec.deletingLink(e)
		if e.Selector == "" || logoutName.MatchString(e.Name) || (!e.isClickable() && !e.isSubmit() && !deletes) ||
			deletes && r.leavesLink(role, link) {
			continue
		}
		trigger := TriggerName
		if !destructiveName.MatchString(e.Name) {
			trigger = TriggerAddress
		}
		act := r.rec.action(model.ElementID(state, e.Role, e.Name, ord), e)
		if r.rec.actions[act].Destructive {
			r.addDestructive(destructive{role: role, route: route, path: path, state: state, opener: opener,
				action: act, trigger: trigger, element: e})
		}
	}
}

// leavesLink reports whether a link that deletes is not to be run: it is excluded, or another one of the role does the
// same to another record. A list has one in each row, and each of them costs two resets.
func (r *run) leavesLink(role string, t target) bool {
	if excluded(r.in.Exclude, t.path) {
		r.addExcluded(t.path)
		return true
	}
	key := role + "\x1flink " + t.pattern + "?" + digits.ReplaceAllString(t.query, "")
	seen := r.destructSeen[key]
	r.destructSeen[key] = true
	return seen || r.skip(t.pattern)
}

var digits = regexp.MustCompile(`\d+`)

func (r *run) addDestructive(d destructive) {
	key := d.role + "\x1f" + d.action
	if r.destructSeen[key] {
		return
	}
	r.destructSeen[key] = true
	r.destructive = append(r.destructive, d)
}

// detected handles a click that turned out to be destructive: one that opened a confirmation
// dialog, which the tab dismissed, is queued to run with its resets; one that sent a DELETE already
// ran, so the database is reset after it.
func (r *run) detected(ctx context.Context, role string, it item, state string, c clickAction,
	after Page) error {
	trigger := ""
	switch {
	case slices.ContainsFunc(after.Requests, func(q Request) bool { return q.Method == "DELETE" }):
		trigger = TriggerDelete
	case after.Confirmed:
		trigger = TriggerDialog
	default:
		return nil
	}
	a := r.rec.actions[c.action]
	a.Destructive = true
	r.rec.actions[c.action] = a
	d := destructive{role: role, route: it.route, path: it.path, state: state, action: c.action, trigger: trigger,
		element: c.element}
	if trigger == TriggerDialog {
		r.addDestructive(d)
		return nil
	}
	r.destructSeen[role+"\x1f"+c.action] = true
	rec := r.record(d)
	rec.Executed, rec.Reason = true, "sent DELETE before it was known as destructive"
	r.report.Destructive = append(r.report.Destructive, rec)
	if r.c.deps.Resetter == nil {
		return nil
	}
	return r.reset(ctx, d, ResetAfter)
}

func (r *run) record(d destructive) DestructiveRecord {
	return DestructiveRecord{Role: d.role, Route: d.route, State: d.state, Action: d.action, Name: d.element.Name,
		Trigger: d.trigger}
}

// runDestructive runs the destructive actions queued so far (HU-EXP-04).
func (r *run) runDestructive(ctx context.Context) error {
	for r.destructDone < len(r.destructive) {
		d := r.destructive[r.destructDone]
		r.destructDone++
		if r.destructSeen[d.rowKey()] {
			rec := r.record(d)
			rec.Reason = "the same action of another record already ran"
			r.report.Destructive = append(r.report.Destructive, rec)
			continue
		}
		rec, err := r.destroy(ctx, d)
		if err != nil {
			return err
		}
		if rec.Executed {
			r.destructSeen[d.rowKey()] = true
		}
		r.report.Destructive = append(r.report.Destructive, rec)
	}
	return nil
}

// rowKey is the same for the button of each record of a list, which differ in their numbers. One of them says what all
// do, and each costs two resets (crud_application had more than sixty).
func (d destructive) rowKey() string {
	return strings.Join([]string{"row", d.role, d.route, d.trigger, d.element.Role,
		digits.ReplaceAllString(d.element.Name, ""), digits.ReplaceAllString(d.element.Selector, ""),
		digits.ReplaceAllString(d.opener, "")}, "\x1f")
}

// destroy resets the database, logs in again, reaches the action and runs it accepting its
// confirmation, records the transition and resets the database again, so the next screens show the
// template data (CA-EXP-04.1).
func (r *run) destroy(ctx context.Context, d destructive) (DestructiveRecord, error) {
	rec := r.record(d)
	tab, ok := r.tabs[d.role]
	switch {
	case r.c.deps.Resetter == nil:
		rec.Reason = "no database reset available"
		return rec, nil
	case !ok || !r.loggedIn(d.role):
		rec.Reason = "role not logged in"
		return rec, nil
	}
	if reason := r.limit(); reason != "" {
		r.report.Stopped = reason
		rec.Reason = "limit: " + reason
		return rec, nil
	}
	if err := r.reset(ctx, d, ResetBefore); err != nil {
		return rec, err
	}
	page, reason, err := r.reach(ctx, tab, d)
	if err != nil {
		return rec, err
	}
	if reason == "" {
		reason = r.confirm(ctx, tab, d, page)
	}
	rec.Executed, rec.Reason = reason == "", reason
	return rec, r.reset(ctx, d, ResetAfter)
}

// A reset runs commands in the container of the database while the application goes on using it, so one may fail and
// the next one work.
const (
	resetTries = 3
	resetPause = 500 * time.Millisecond
)

// reset restores the template data, logs it and logs the role in again.
func (r *run) reset(ctx context.Context, d destructive, when string) error {
	seq := len(r.report.Resets) + 1
	r.c.deps.Logger.InfoContext(ctx, "database reset", "seq", seq, "when", when, "role", d.role, "action", d.action)
	err := r.c.deps.Resetter.Reset(ctx)
	for try := 1; err != nil && try < resetTries && ctx.Err() == nil; try++ {
		r.c.deps.Logger.WarnContext(ctx, "database reset failed, trying again", "error", err)
		if perr := r.c.deps.Pause(ctx, resetPause); perr != nil {
			break
		}
		err = r.c.deps.Resetter.Reset(ctx)
	}
	if err != nil {
		return fmt.Errorf("explore: reset the database %s %s: %w", when, d.action, err)
	}
	r.report.Resets = append(r.report.Resets, ResetRecord{Seq: seq, Role: d.role, Action: d.action, When: when})
	return nil
}

// reach logs the role in again, since a reset can remove its session, loads the page of the action
// and opens its dialog or menu. It returns why the action could not be reached, or "".
func (r *run) reach(ctx context.Context, tab Tab, d destructive) (Page, string, error) {
	if ok, err := r.relogin(ctx, tab, d.role); err != nil || !ok {
		return Page{}, "login after the reset failed", err
	}
	page, err := r.open(ctx, tab, r.base.String()+d.path)
	if err != nil {
		return Page{}, "", fmt.Errorf("%w: visit %s: %w", ErrBrowser, d.path, err)
	}
	r.report.Visits++
	if d.opener == "" {
		return page, "", nil
	}
	if page, err = tab.Click(ctx, d.opener); err != nil {
		return Page{}, "opening its dialog failed", nil
	}
	return page, "", nil
}

// reenter opens again the sessions that the resets of the destructive actions closed, for what is left to visit.
func (r *run) reenter(ctx context.Context) error {
	if len(r.report.Resets) == 0 {
		return nil
	}
	for _, role := range r.roles {
		tab, ok := r.tabs[role.Name]
		if !ok || role.Name == AnonymousRole || !r.loggedIn(role.Name) {
			continue
		}
		if in, err := r.relogin(ctx, tab, role.Name); err != nil {
			return err
		} else if !in {
			r.c.deps.Logger.WarnContext(ctx, "login after the destructive actions failed", "role", role.Name)
		}
	}
	return nil
}

// relogin submits the login form again when the session of role ended; it is not recorded in
// the model, which already has the login.
func (r *run) relogin(ctx context.Context, tab Tab, roleName string) (bool, error) {
	if from, ok := r.providerAt[roleName]; ok {
		return r.reenterWithProvider(ctx, tab, from)
	}
	i := slices.IndexFunc(r.roles, func(x Role) bool { return x.Name == roleName })
	if i < 0 || r.roles[i].Login == "" {
		return true, nil
	}
	loginPath := r.loginPath // where the first login found the form
	if loginPath == "" {
		loginPath = r.in.LoginPath
	}
	if loginPath == "" {
		loginPath = DefaultLoginPath
	}
	page, err := r.open(ctx, tab, r.base.String()+loginPath)
	if err != nil {
		return false, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	page = r.openedLogin(ctx, tab, page)
	form, ok := findLoginForm(page.Elements)
	if !page.hasPassword() || !ok {
		return !page.hasPassword(), nil // still logged in, or no form to use
	}
	fills := []Fill{{Selector: form.user.Selector, Value: r.roles[i].Login},
		{Selector: form.password.Selector, Value: r.roles[i].Password}}
	landing, err := tab.Submit(ctx, fills, form.submit.Selector)
	if err != nil {
		return false, fmt.Errorf("%w: submit login: %w", ErrBrowser, err)
	}
	return r.entered(landing, r.data.pattern(pathOf(page.URL))), nil
}

// confirm runs the action accepting its JavaScript dialog, confirms the dialog of the page it opens
// if any, and records the result. It returns why the action failed, or "".
func (r *run) confirm(ctx context.Context, tab Tab, d destructive, page Page) string {
	after, err := tab.Confirm(ctx, d.element.Selector)
	if err != nil {
		r.c.deps.Logger.DebugContext(ctx, "destructive click failed", "role", d.role, "action", d.action,
			"error", err)
		return "click failed"
	}
	if btn, ok := pageConfirm(page, after); ok {
		if after, err = tab.Confirm(ctx, btn.Selector); err != nil {
			return "confirmation in the page failed"
		}
	}
	c := clickAction{action: d.action, element: d.element}
	r.destroying = true
	_, changed := r.clicked(d.role, d.route, d.state, page, c, after)
	r.destroying = false
	if !changed {
		r.selfTransition(d, after)
	}
	return ""
}

// pageConfirm finds the button that confirms the action in a dialog the action opened on the same
// page: a new button whose name confirms.
func pageConfirm(before, after Page) (Element, bool) {
	if !after.Dialog || before.Dialog || pathOf(after.URL) != pathOf(before.URL) {
		return Element{}, false
	}
	for _, e := range after.Elements {
		known := slices.ContainsFunc(before.Elements, func(b Element) bool { return b.Selector == e.Selector })
		if !known && e.Selector != "" && (e.Tag == "button" || e.Role == "button") && confirmName.MatchString(e.Name) {
			return e, true
		}
	}
	return Element{}, false
}

// selfTransition records an action that left the page with the same structure, such as a list
// with one row less: a transition from the state to itself.
func (r *run) selfTransition(d destructive, after Page) {
	reqs := r.rec.requests(d.role, d.action, after.Requests)
	r.actionRequests(d.role, d.action, after, reqs)
	result := model.ResultSuccess
	if len(after.problems()) > 0 {
		result = model.ResultServerError
	}
	t := model.Transition{From: d.state, Action: d.action, To: d.state, Role: r.rec.roles[d.role], Result: result}
	t.ID = model.TransitionID(t.From, t.Action, t.To, t.Role)
	r.rec.transitions[t.ID] = t
}

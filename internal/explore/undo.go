package explore

import (
	"context"
	"regexp"
	"slices"
)

// A form with a password may change the one of who sends it, or leave another session open. It is an experiment that
// can be undone: the data goes back to the template and the roles enter again. Before, a page with a password lost all
// its forms, also the one where an administrator creates a user and the profile next to the change of password
// (Health-Care, AmmaPickles, planvio).

// currentPassword matches the field that asks for the password that the user has now.
var currentPassword = regexp.MustCompile(`(?i)current|old|actual|anterior|antigua|existing|present`)

// canUndo reports whether the forms with a password that a role sees at route can be sent: the login is not one of
// them, and what they change can be put back.
func (r *run) canUndo(role, route string) bool {
	return r.c.deps.Resetter != nil && role != AnonymousRole && r.loggedIn(role) && !r.isLogin(route)
}

// sends reports whether the forms of a page can be sent: without a password, always.
func (r *run) sends(role, route string, page Page) bool {
	return !page.hasPassword() || r.guestForm(role, route) || r.canUndo(role, route)
}

// guarded reports whether f has a password and a role with a session sends it.
func (f form) guarded() bool {
	return f.role != AnonymousRole && (Page{Elements: f.fields}).hasPassword()
}

// ofVisitor reports whether a form with a password is of a page open to everybody, as the sign-up: the visitor sends
// it, without a session to lose.
func (r *run) ofVisitor(f form) bool {
	return f.guarded() && r.rec.screen(f.route).access[AnonymousRole] == AccessAllowed
}

// kinds are the submissions of f. The change of the own password is never sent with valid values: they say nothing that
// the refused ones do not. Its boundary one has the new password twice, still too short: a server that compares them
// first says nothing of the length when they differ (AmmaPickles).
func (f form) kinds() []probeKind {
	if f.guarded() && f.risksSession() {
		return []probeKind{probeEmpty, probeInvalid, probeBoundary}
	}
	return probeKinds
}

// onlyValid is what is left to send of f when the other submissions would say nothing new.
func (f form) onlyValid() []probeKind {
	if slices.Contains(f.kinds(), probeValid) {
		return []probeKind{probeValid}
	}
	return nil
}

// undo puts the data back after a submission of a form with a password that was not clearly refused.
func (r *run) undo(ctx context.Context, f form, rec ProbeRecord) error {
	if !f.guarded() || r.c.deps.Resetter == nil || len(rec.Messages) > 0 || rec.mute {
		return nil
	}
	if err := r.reset(ctx, destructive{role: f.role, action: f.action}, ResetAfter); err != nil {
		return err
	}
	return r.reenter(ctx)
}

// ownPassword writes the password of the role where the form asks for the current one: with a wrong one, no server gets
// to look at the new one. The others get the short ones that show their rules.
func (r *run) ownPassword(f form, kind probeKind, fills []Fill) []Fill {
	i := slices.IndexFunc(r.roles, func(x Role) bool { return x.Name == f.role })
	if i < 0 || !f.guarded() || kind != probeInvalid && kind != probeBoundary {
		return fills
	}
	short := shortPasswords
	if kind == probeBoundary {
		short = []string{shortPasswords[0], shortPasswords[0]}
	}
	for _, e := range f.fields {
		at := slices.IndexFunc(fills, func(x Fill) bool { return x.Selector == e.Selector })
		switch {
		case at < 0 || !e.isPassword():
		case e.asksCurrent():
			fills[at].Value = r.roles[i].Password
		case len(short) > 0:
			fills[at].Value, short = short[0], short[1:]
		}
	}
	return fills
}

// asksCurrent reports whether a field asks for the password that the user has now.
func (e Element) asksCurrent() bool {
	return e.isPassword() && (currentPassword.MatchString(e.Field) || currentPassword.MatchString(e.Name))
}

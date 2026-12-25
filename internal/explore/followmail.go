package explore

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// recovers matches the routes of a page that sends a mail to get back into an account.
var recovers = regexp.MustCompile(`(?i)forgot|recover|reset|remind|password|restablecer|olvid|contrase`)

// followMail visits the pages behind an address of one use, such as the one to choose another password. No value can be
// invented for them: the system itself makes it, and sends it by mail. So the mail is asked for, as the user who forgot
// the password, and its links are followed. It is the last step, since the probes of those pages change the password,
// and it needs the data to be put back afterwards.
func (r *run) followMail(ctx context.Context) error {
	pending := r.oneUseRoutes()
	if r.c.deps.Outbox == nil || r.c.deps.Resetter == nil || r.only != nil || len(pending) == 0 || r.limit() != "" {
		return nil
	}
	if err := r.askRecovery(ctx); err != nil {
		return err
	}
	links, err := r.c.deps.Outbox.Links(ctx)
	if err != nil {
		r.c.deps.Logger.WarnContext(ctx, "the mail of the system was not read", "error", err)
		return nil
	}
	for _, link := range links {
		path, route := r.mailTarget(link)
		if !slices.Contains(pending, route) || r.known[route] != nil || r.limit() != "" {
			continue
		}
		if err := r.visitMailed(ctx, path, route); err != nil {
			return err
		}
	}
	return nil
}

// oneUseRoutes returns the declared routes with a value of one use that nobody has opened.
func (r *run) oneUseRoutes() []string {
	var out []string
	for _, declared := range r.in.Patterns {
		route := r.data.pattern(declared)
		if oneUse.MatchString(route) && r.known[route] == nil && !r.skip(route) && !excluded(r.in.Exclude, route) {
			out = append(out, route)
		}
	}
	return out
}

// mailTarget returns the path of a link of a mail and its route. The host is the one that the author configured, and
// only the path counts: the browser never leaves the sandbox.
func (r *run) mailTarget(link string) (path, route string) {
	u, err := url.Parse(link)
	if err != nil || u.Path == "" {
		return "", ""
	}
	return u.RequestURI(), r.data.pattern(u.Path)
}

// askRecovery sends the forms that ask only for the account to recover, once for each page.
func (r *run) askRecovery(ctx context.Context) error {
	i := slices.IndexFunc(r.roles, func(role Role) bool { return role.Login != "" })
	if i < 0 {
		return nil
	}
	login, sent := r.roles[i].Login, map[string]bool{}
	for _, f := range r.forms {
		if sent[f.route] || len(f.fields) != 1 || !recovers.MatchString(f.route) || !takesLogin(f.fields[0], login) {
			continue
		}
		sent[f.route] = true
		tab, err := r.visitorTab(ctx)
		if err != nil {
			return err
		}
		if _, err := r.open(ctx, tab, r.base.String()+f.path); err != nil {
			return fmt.Errorf("%w: visit %s: %w", ErrBrowser, f.path, err)
		}
		if _, err := tab.Submit(ctx, []Fill{{Selector: f.fields[0].Selector, Value: login}},
			f.submit.Selector); err != nil {
			r.c.deps.Logger.DebugContext(ctx, "recovery not sent", "route", f.route, "error", err)
		}
	}
	return nil
}

// takesLogin reports whether a field can hold the login of a user.
func takesLogin(e Element, login string) bool {
	return e.Tag == "input" && isUserType(e.Type) && (e.Type != "email" || strings.Contains(login, "@"))
}

// visitMailed visits the page of a link of a mail, as who has no session. One that does not answer leaves no trace.
func (r *run) visitMailed(ctx context.Context, path, route string) error {
	tab, err := r.visitorTab(ctx)
	if err != nil {
		return err
	}
	page, err := r.open(ctx, tab, r.base.String()+path)
	if err != nil {
		return fmt.Errorf("%w: visit %s: %w", ErrBrowser, route, err)
	}
	if page.Status >= 400 || page.TimedOut || accessOf(r.data, route, page) != AccessAllowed {
		return nil
	}
	r.known[route] = &knownRoute{sample: path, declared: true}
	r.guests[route] = true
	if _, err := r.visit(ctx, tab, AnonymousRole, item{path: path, route: route, page: &page}); err != nil {
		return err
	}
	r.known[route].linked = false // a mail leads to it, not the interface
	return r.probeForms(ctx)
}

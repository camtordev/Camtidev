package explore

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/llm"
)

// signUpWords name a sign-up, in the text or the address of its link.
var signUpWords = regexp.MustCompile(`(?i)sign[-_ ]?up|\bregist(?:er|ration|ro|rarse|rate)\b|` +
	`create[-_ ](?:an[-_ ]|new[-_ ])?account|crear[-_ ](?:una[-_ ])?cuenta`)

// loginName matches the field of a sign-up with the name that later enters the login.
var loginName = regexp.MustCompile(`(?i)user[-_ ]?name|login|usuario|nick`)

// maxSignUpPages is how many pages are opened to find the sign-up.
const maxSignUpPages = 4

// signUpRole creates the user of role with the sign-up that the application offers to everybody, and returns the login
// page to try again; without elements when it could not. Only the single user of a project is created so: a sign-up
// gives all of them the same permissions, and the report would say of an administrator what a new user can do.
func (r *run) signUpRole(ctx context.Context, tab Tab, role Role, login Page) (Page, error) {
	users := slices.DeleteFunc(slices.Clone(r.roles), func(x Role) bool { return x.Login == "" })
	if !r.in.SignUp || r.only != nil || len(users) != 1 {
		return Page{}, nil
	}
	// Its own session: many applications open one for who signs up.
	own, err := r.c.deps.Browser.Open(ctx)
	if err != nil {
		return Page{}, fmt.Errorf("%w: open tab: %w", ErrBrowser, err)
	}
	defer func() { _ = own.Close(context.WithoutCancel(ctx)) }()
	sent, err := r.sendSignUp(ctx, own, role, login)
	if err != nil || !sent {
		return Page{}, err
	}
	again, err := r.open(ctx, tab, login.URL)
	if err != nil {
		return Page{}, fmt.Errorf("%w: visit login page: %w", ErrBrowser, err)
	}
	return again, nil
}

// sendSignUp finds the sign-up from the login page, or among the declared routes, and sends it for role.
func (r *run) sendSignUp(ctx context.Context, tab Tab, role Role, login Page) (bool, error) {
	for _, address := range r.signUpPages(login) {
		page, err := r.open(ctx, tab, address)
		if err != nil {
			return false, fmt.Errorf("%w: visit sign-up page: %w", ErrBrowser, err)
		}
		found, ok := passwordForm(page.Elements, true)
		if !ok || page.Status >= 400 {
			continue
		}
		f := form{role: role.Name, route: r.data.pattern(pathOf(page.URL)), submit: found.submit,
			fields: formFields(page.Elements, found.password.Form)}
		values, _, err := r.formValues(ctx, f, llm.TierFast)
		if err != nil {
			return false, nil // the budget ended: the login stays rejected
		}
		fills := make([]Fill, 0, len(f.fields))
		for _, e := range f.fields {
			fills = append(fills, Fill{Selector: e.Selector, Value: cmp.Or(credential(e, role), values[e.Field])})
		}
		if err := acceptAll(ctx, tab, page.Elements, found.password.Form); err != nil {
			return false, fmt.Errorf("%w: accept the terms of the sign-up: %w", ErrBrowser, err)
		}
		after, err := tab.Submit(ctx, fills, found.submit.Selector)
		if err != nil {
			return false, fmt.Errorf("%w: submit the sign-up: %w", ErrBrowser, err)
		}
		r.c.deps.Logger.InfoContext(ctx, "sign-up of the application sent for the user of the dev", "role", role.Name,
			"route", f.route, "status", after.Status, "at", r.rec.relative(after.URL), "said", answerOf(page, after, f))
		return true, nil
	}
	return false, nil
}

// signUpPages returns the addresses that may be the sign-up: the links of the login page, then the declared routes.
func (r *run) signUpPages(login Page) []string {
	var out []string
	add := func(address string) {
		if len(out) < maxSignUpPages && !slices.Contains(out, address) {
			out = append(out, address)
		}
	}
	for _, e := range login.Elements {
		if u, err := r.base.Parse(e.Href); e.isLink() && err == nil && u.Host == r.base.Host &&
			signUpWords.MatchString(e.Name+" "+u.Path) && !excluded(r.in.Exclude, u.Path) {
			add(u.String())
		}
	}
	for _, p := range r.in.Routes {
		if signUpWords.MatchString(p) && !strings.Contains(p, "{") && !excluded(r.in.Exclude, p) {
			add(r.base.String() + p)
		}
	}
	return out
}

// credential returns what the sign-up field e takes from the user of the dev, or "" when it is another thing.
func credential(e Element, role Role) string {
	switch isMail := strings.Contains(role.Login, "@"); {
	case strings.EqualFold(e.Type, "password"):
		return role.Password
	case strings.EqualFold(e.Type, "email") || mailField.MatchString(e.Field):
		if isMail {
			return role.Login
		}
		return role.Login + exampleDomain
	case loginName.MatchString(e.Field + " " + e.Label):
		if name, _, found := strings.Cut(role.Login, "@"); found {
			return name
		}
		return role.Login
	}
	return ""
}

// mailField matches the field of an address of mail that is written as text.
var mailField = regexp.MustCompile(`(?i)(^|[-_\[.])(e?-?mail|correo)`)

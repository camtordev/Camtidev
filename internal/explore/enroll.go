package explore

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Enrolled is what the application was left with after somebody used it for the first time.
type Enrolled struct {
	// Gate is the page that stood in front of the others, or ""; Passed says that it no longer does.
	Gate   string `json:"gate,omitempty"`
	Passed bool   `json:"passed,omitempty"`
	// SignedUp are the roles whose sign-up was sent.
	SignedUp []string `json:"signedUp,omitempty"`
}

// Enroll uses the application as its first user would, so that it creates its own users in its own way: it goes
// through the page that stands in front of the others, when there is one, and sends the sign-up for each role. What
// the application writes for a user is valid by construction, whatever its tables, its hash or its framework are.
func (c *Crawler) Enroll(ctx context.Context, in Input) (Enrolled, error) {
	base, err := url.Parse(strings.TrimSuffix(in.BaseURL, "/"))
	if err != nil || base.Host == "" || c.deps.Browser == nil {
		return Enrolled{}, fmt.Errorf("%w: base URL %q", ErrInvalidInput, in.BaseURL)
	}
	base.Host = plainHost(base)
	in.BaseURL, in.Only = base.String(), []string{}
	r := newRun(c, in, base)
	var out Enrolled
	if len(r.roles) == 0 {
		return out, nil
	}
	err = r.inOwnTab(ctx, func(tab Tab) error {
		var err error
		out.Gate, out.Passed, err = r.passGate(ctx, tab, r.firstUser())
		return err
	})
	if err != nil || out.Gate != "" {
		return out, err // what the gate created, if it did, is seen in the next check
	}
	for _, role := range r.roles {
		err := r.inOwnTab(ctx, func(tab Tab) error {
			sent, err := r.signUpFrom(ctx, tab, role)
			if sent {
				out.SignedUp = append(out.SignedUp, role.Name)
			}
			return err
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// inOwnTab runs do in a session of its own: many applications open one for who signs up.
func (r *run) inOwnTab(ctx context.Context, do func(Tab) error) error {
	tab, err := r.c.deps.Browser.Open(ctx)
	if err != nil {
		return fmt.Errorf("%w: open tab: %w", ErrBrowser, err)
	}
	return errors.Join(do(tab), tab.Close(context.WithoutCancel(ctx)))
}

// firstUser is the role that an application asks for when it is installed: its administrator, or the first one.
func (r *run) firstUser() Role {
	for _, role := range r.roles {
		if adminRole.MatchString(role.Name) {
			return role
		}
	}
	return r.roles[0]
}

// signUpFrom sends the sign-up of the application for role, found from the page of its login.
func (r *run) signUpFrom(ctx context.Context, tab Tab, role Role) (bool, error) {
	page, err := r.open(ctx, tab, r.base.String()+"/")
	if err != nil {
		return false, fmt.Errorf("%w: visit start page: %w", ErrBrowser, err)
	}
	if !page.hasPassword() || onlySignsUp(page.Elements) {
		login, err := r.loginPage(ctx, tab, page)
		if err != nil {
			return false, err
		}
		login.Elements = append(login.Elements, page.Elements...) // the start page may be the one that links it
		page = login
	}
	return r.sendSignUp(ctx, tab, role, page)
}

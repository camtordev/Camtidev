package explore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// LoginCheck only signs in with the test users, as the exploration does, and explores nothing.
type LoginCheck struct{ stage *Stage }

// NewLoginCheck returns a check with the options of the exploration.
func NewLoginCheck(opts StageOptions) *LoginCheck {
	opts.Regen, opts.Users = false, pipeline.ArtifactRef{}
	return &LoginCheck{stage: NewStage(opts)}
}

// Inputs returns the artifacts that Check reads through the environment of the stage that calls it.
func (c *LoginCheck) Inputs() []pipeline.ArtifactRef { return c.stage.Inputs() }

// Check signs in with the first of the users of each role, with a browser of its own.
func (c *LoginCheck) Check(ctx context.Context, env pipeline.StageEnv, users []seed.UserRecord) ([]Login, error) {
	sys, err := execution.LoadSystem(env.InputPath(execution.SystemArtifact()), nil)
	if err != nil {
		return nil, err
	}
	rc, err := recipe.Load(env.InputPath(execution.RecipeArtifact()))
	if err != nil {
		return nil, fmt.Errorf("explore: %w", err)
	}
	in, err := c.stage.declared(env)
	if err != nil {
		return nil, err
	}
	target := TargetOf(sys, rc)
	if err := c.stage.simulatedProviders(env, sys, rc, &target); err != nil {
		return nil, err
	}
	in.AnalysisKey, in.Roles, in.Only = env.Workspace.AnalysisKey(), rolesOf(users), []string{}
	in.Exclude, in.Limits = c.stage.opts.Exclude, c.stage.opts.Limits
	in.Language, in.ProviderLogin = c.stage.opts.Language, len(target.Hosts) > 0
	browser, err := newSturdy(ctx, func(ctx context.Context) (Session, error) {
		return c.stage.opts.Launcher.Launch(ctx, target)
	}, env.Logger)
	if err != nil {
		return nil, err
	}
	in.BaseURL = browser.session.BaseURL()
	logins, err := New(Deps{Browser: browser, Clock: c.stage.opts.Clock, Logger: env.Logger}).SignIn(ctx, in)
	return logins, errors.Join(err, browser.session.Close(ctx))
}

// maxPanels is how many pages of its own are opened with each role.
const maxPanels = 3

// SignIn signs in with every role and opens, with each one, the first declared pages that are called as it: a user who
// enters without the permissions of its role sees none of its pages (AmmaPickles-Ecommerce, whose administrator got 403
// in all /admin), and that login is not a good one.
func (c *Crawler) SignIn(ctx context.Context, in Input) ([]Login, error) {
	base, err := url.Parse(strings.TrimSuffix(in.BaseURL, "/"))
	if err != nil || base.Host == "" || c.deps.Browser == nil {
		return nil, fmt.Errorf("%w: base URL %q", ErrInvalidInput, in.BaseURL)
	}
	base.Host = plainHost(base)
	in.BaseURL, in.Only = base.String(), []string{}
	r := newRun(c, in, base)
	defer r.closeTabs(ctx)
	for _, role := range r.roles {
		if err := r.exploreRole(ctx, role); err != nil {
			return nil, err
		}
	}
	for i, l := range r.report.Logins {
		if !l.OK {
			continue
		}
		refused, err := r.refusedPanels(ctx, l.Role)
		if err != nil {
			return nil, err
		}
		if len(refused) > 0 {
			r.report.Logins[i].OK = false
			r.report.Logins[i].Error = "it signs in, but without the permissions of its role, refused at " +
				strings.Join(refused, ", ")
		}
	}
	return r.report.Logins, nil
}

// OwnPage reports whether an address is called as a role: /doctor or /doctor-dash for a doctor, and any panel of an
// administrator. A plural, as /customers, is the list that others keep of them.
func OwnPage(role, address string) bool {
	name := strings.ToLower(role)
	first, _, _ := strings.Cut(strings.TrimPrefix(strings.ToLower(address), "/"), "/")
	rest, called := strings.CutPrefix(first, name)
	return name != "" && called && (rest == "" || strings.ContainsAny(rest[:1], "-_.")) ||
		strings.Contains(name, "admin") && strings.Contains(first, "admin")
}

// refusedPanels returns the pages called as a role when all of the ones that were opened refuse it.
func (r *run) refusedPanels(ctx context.Context, role string) ([]string, error) {
	tab := r.tabs[role]
	var refused []string
	if tab == nil {
		return nil, nil
	}
	for _, p := range r.in.Routes {
		if !OwnPage(role, p) || loginRoute.MatchString(p) || logoutPath.MatchString(p) || excluded(r.in.Exclude, p) {
			continue
		}
		page, err := r.open(ctx, tab, r.base.String()+p)
		if err != nil {
			return nil, fmt.Errorf("%w: visit %s: %w", ErrBrowser, p, err)
		}
		if accessOf(r.data, r.data.pattern(p), page) != AccessDenied || page.Status == http.StatusNotFound {
			return nil, nil
		}
		if refused = append(refused, p); len(refused) == maxPanels {
			break
		}
	}
	return refused, nil
}

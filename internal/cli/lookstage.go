package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// The stage that visits the running system and its file.
const (
	lookStageName = "look"
	lookFile      = "app.json"
)

// ErrAppUnreachable is returned when the running system of --app could not be visited.
var ErrAppUnreachable = errors.New("cli: the running system could not be visited")

// RunningApp is a system that the dev already has running (ADR-035).
type RunningApp struct {
	// URL is its address, such as http://localhost:3000.
	URL string
	// Users enter it, one for each role; empty means the ones of config.yml.
	Users []live.User
	// Login is the path of its login; empty looks for it.
	Login string
}

func lookArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: lookStageName, Name: lookFile, FormatVersion: 1}
}

// lookStage visits the running system as each role and saves what is on its screens. The system is the one of the dev
// or, without it, the one that Bunji started. It opens only what the code proves harmless.
type lookStage struct {
	// app is the system of the dev; nil means the one of the sandbox, whose users are in the artifact users.
	app   *RunningApp
	users pipeline.ArtifactRef
	// hidden takes out of the map what the dev excluded, so it is never visited.
	hidden hider
	// chrome is the path of the browser, and limit how long the visit can take.
	chrome string
	limit  time.Duration
}

var (
	_ pipeline.Stage     = lookStage{}
	_ pipeline.Refresher = lookStage{}
)

func (lookStage) Name() string { return lookStageName }

// Refresh visits the system of the dev in every run: nothing says whether it changed.
func (s lookStage) Refresh() bool { return s.app != nil }

func (s lookStage) Inputs() []pipeline.ArtifactRef {
	if s.app != nil {
		return []pipeline.ArtifactRef{ingest.SourceArtifact()}
	}
	return []pipeline.ArtifactRef{ingest.SourceArtifact(), execution.SystemArtifact(), s.users}
}

func (lookStage) Outputs() []pipeline.ArtifactRef { return []pipeline.ArtifactRef{lookArtifact()} }

// Run writes look/app.json. When the system of the sandbox cannot be visited the run goes on, and the brain says it;
// with the system of the dev it ends, since the visit is what was asked.
func (s lookStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	opt := live.Options{Chrome: s.chrome, Limit: s.limit}
	if m, err := codemap.Read(env.InputPath(ingest.SourceArtifact())); err != nil {
		env.Logger.WarnContext(ctx, "the code could not be read, so only the entry is visited", "error", err)
	} else {
		if err := s.hidden.hide(m); err != nil {
			return fmt.Errorf("cli: look: %w", err)
		}
		opt.Routes, opt.Fixed, opt.Reads = m.Paths(), m.Has, m.Reads()
	}
	if err := s.target(env, &opt); err != nil {
		return err
	}
	why := ""
	res, err := live.Explore(ctx, opt)
	switch {
	case err != nil && ctx.Err() != nil:
		return fmt.Errorf("cli: look: %w", err)
	case err != nil && s.app != nil:
		return fmt.Errorf("%w: %w", ErrAppUnreachable, err)
	case err != nil:
		env.Logger.WarnContext(ctx, "the system started but could not be visited", "error", err)
		res, why = nil, err.Error()
	default:
		env.Logger.InfoContext(ctx, "visited", "screens", len(res.Pages), "roles", res.Roles, "blocked", res.Blocked,
			"avoided", len(res.Avoided))
	}
	data, err := json.Marshal(look{App: res, Why: why})
	if err != nil {
		return fmt.Errorf("cli: look: %w", err)
	}
	if err := os.WriteFile(env.OutputPath(lookFile), data, 0o600); err != nil {
		return fmt.Errorf("cli: look: write: %w", err)
	}
	return nil
}

// look is the content of look/app.json; App is nil when the system could not be visited.
type look struct {
	App *live.Result `json:"app"`
	// Why says what stopped the visit.
	Why string `json:"why,omitempty"`
}

// forgetFailedVisit removes the result of a visit that could not be done, so the next run tries it again: what stopped
// it, such as a missing browser, is outside what the pipeline compares.
func forgetFailedVisit(ws pipeline.Workspace) error {
	var l look
	if err := readJSONFile(ws.ArtifactPath(lookArtifact()), &l); err != nil || l.App != nil {
		return nil // there is no visit, or it was done
	}
	if err := os.RemoveAll(ws.StageDir(lookStageName)); err != nil {
		return fmt.Errorf("cli: forget the failed visit: %w", err)
	}
	return nil
}

// target says in opt where the system is and who enters it.
func (s lookStage) target(env pipeline.StageEnv, opt *live.Options) error {
	if s.app != nil {
		opt.URL, opt.Users, opt.Login = s.app.URL, s.app.Users, s.app.Login
		return nil
	}
	sys, err := execution.LoadSystem(env.InputPath(execution.SystemArtifact()), nil)
	if err != nil {
		return fmt.Errorf("cli: look: %w", err)
	}
	var users []seed.UserRecord
	if err := readJSONFile(env.InputPath(s.users), &users); err != nil {
		return err
	}
	opt.URL = sys.URL
	seen := map[string]bool{}
	for _, u := range users {
		if seen[u.Role] {
			continue
		}
		seen[u.Role] = true
		user := live.User{Role: u.Role, User: u.Login, Password: u.Password}
		if strings.HasPrefix(u.Page, "/") {
			user.Login = u.Page
		}
		opt.Users = append(opt.Users, user)
	}
	return nil
}

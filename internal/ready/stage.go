package ready

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/seed/synth"
	"github.com/camtordev/bunji/internal/workbench"
)

// Names of the stage and its artifacts.
const (
	// StageName is the pipeline stage that leaves the application ready.
	StageName = "ready"
	// ReportFile has the last check of the logins and the commands of the agent.
	ReportFile = "report.json"
	// UsersFile lists the test users that sign in, with their credentials.
	UsersFile = "users.json"
)

// UsersArtifact is users.json, read by the exploration.
func UsersArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: UsersFile, FormatVersion: 1}
}

// LoginCheck signs in with the test users in the environment of a stage.
type LoginCheck interface {
	// Inputs are the artifacts that Check reads.
	Inputs() []pipeline.ArtifactRef
	// Check returns one result for each role.
	Check(ctx context.Context, env pipeline.StageEnv, users []seed.UserRecord) ([]explore.Login, error)
}

// Data prepares the data of the system again in the environment of a stage; the seed stage is one.
type Data interface {
	// Again prepares the data for the same users.
	Again(ctx context.Context, env pipeline.StageEnv, users []seed.UserRecord) (*seed.Report, error)
}

// envData is Data in the environment of a stage.
type envData struct {
	data Data
	env  pipeline.StageEnv
}

func (d envData) Prepare(ctx context.Context, users []seed.UserRecord) ([]string, error) {
	rep, err := d.data.Again(ctx, d.env, users)
	if err != nil {
		return nil, err
	}
	return notesOf(*rep), nil
}

// Stage is the pipeline stage that leaves the application ready.
type Stage struct {
	gw    llm.Gateway
	check LoginCheck
	data  Data
	// paused is the work that goes on when the application has been built again.
	paused *Paused
	// asker asks the dev when the users still do not enter; nil asks nothing.
	asker execution.Asker
	// box opens the containers of the running system; tests replace it.
	box func(env pipeline.StageEnv) (Containers, Task, error)
}

var (
	_ pipeline.Stage   = (*Stage)(nil)
	_ pipeline.Reviver = (*Stage)(nil)
)

// NewStage returns the stage; gw may be nil, and then it only checks.
func NewStage(gw llm.Gateway, check LoginCheck, data Data) *Stage {
	return &Stage{gw: gw, check: check, data: data, box: running}
}

// WithAsker has the stage ask the dev how the data is loaded and with which users the roles enter, when nothing else
// leaves them in; nil asks nothing. It returns s.
func (s *Stage) WithAsker(a execution.Asker) *Stage {
	s.asker = a
	return s
}

// Amends returns the recipe, which keeps the answers of the dev.
func (s *Stage) Amends() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{execution.RecipeArtifact()}
}

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns the source copy, the running system, what the seed stage left and what the check reads.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	in := []pipeline.ArtifactRef{ingest.SourceArtifact(), execution.SystemArtifact(), execution.RecipeArtifact(),
		seed.UsersArtifact(), seed.ReportArtifact()}
	for _, a := range s.check.Inputs() {
		if !slices.Contains(in, a) {
			in = append(in, a)
		}
	}
	return in
}

// Outputs returns report.json and users.json.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{{Stage: StageName, Name: ReportFile, FormatVersion: 1}, UsersArtifact()}
}

// envCheck is a LoginCheck in the environment of a stage.
type envCheck struct {
	LoginCheck
	env pipeline.StageEnv
}

func (c envCheck) Check(ctx context.Context, users []seed.UserRecord) ([]explore.Login, error) {
	return c.LoginCheck.Check(ctx, c.env, users)
}

// Run checks the logins and has the agent repair the ones that fail. Users that cannot sign in are a warning: the rest
// of the system is explored anyway.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	box, task, err := s.box(env)
	if err != nil {
		return err
	}
	if s.data != nil {
		task.Data = envData{s.data, env}
	}
	gw := s.gw
	if box == nil {
		gw = nil // only a closed sandbox runs what a model proposes
		env.Logger.WarnContext(ctx, "the sandbox is not closed: the agent proposes nothing")
	}
	if gw == nil {
		task.Recipe = nil
	}
	if s.paused != nil && box != nil {
		s.replay(ctx, env, box)
	}
	task.Paused, s.paused = s.paused, nil
	out, err := New(gw, env.Logger).Leave(ctx, task, box, envCheck{s.check, env})
	if err != nil {
		return err
	}
	if out.Paused != nil {
		s.paused = out.Paused
		return pipeline.ErrRebuild
	}
	dev := Dev{Asker: s.asker, Answers: task.Answers, Getenv: os.Getenv, Logger: env.Logger}
	if err := dev.Help(ctx, task, box, envCheck{s.check, env}, &out); err != nil {
		return err
	}
	for _, l := range failed(out.Logins) {
		env.Logger.WarnContext(ctx, "a test user does not sign in", "role", l.Role, "error", l.Error,
			"agent", out.Stopped)
	}
	return errors.Join(writeJSON(env.OutputPath(ReportFile), out), writeJSON(env.OutputPath(UsersFile), out.Users))
}

// replay runs the commands of the agent on the application that was built again; it is told which ones failed.
func (s *Stage) replay(ctx context.Context, env pipeline.StageEnv, box Containers) {
	kept := s.paused.out.Commands[:0:0]
	for _, c := range s.paused.out.Commands {
		if err := s.again(ctx, env, box, c, s.paused.out.Users); err != nil {
			s.paused.lost = append(s.paused.lost, workbench.Cause(err.Error()))
			continue
		}
		kept = append(kept, c)
	}
	s.paused.out.Commands = kept
}

// Revive runs again the commands of the saved report, since the data of a revived system is prepared again.
func (s *Stage) Revive(ctx context.Context, env pipeline.StageEnv) error {
	box, _, err := s.box(env)
	if err != nil {
		return err
	}
	var out Outcome
	var users []seed.UserRecord
	if err := errors.Join(readJSON(env.OutputPath(ReportFile), &out),
		readJSON(env.OutputPath(UsersFile), &users)); err != nil {
		return err
	}
	if len(out.Commands) > 0 && box == nil {
		return errors.New("ready: the sandbox is not closed")
	}
	for _, c := range out.Commands {
		if err := s.again(ctx, env, box, c, users); err != nil {
			return err
		}
	}
	return nil
}

// again repeats one step of the saved report.
func (s *Stage) again(ctx context.Context, env pipeline.StageEnv, box Containers, c Command,
	users []seed.UserRecord) error {
	if c.Enroll {
		if _, err := (envCheck{s.check, env}).Enroll(ctx, users); err != nil {
			return fmt.Errorf("ready: have the application create its users again: %w", err)
		}
		return envData{s.data, env}.GiveRoles(ctx, users)
	}
	if c.RoleChange != nil {
		return envData{s.data, env}.ChangeRole(ctx, *c.RoleChange, false)
	}
	if c.CloneOf != "" {
		return envData{s.data, env}.cloneAgain(ctx, c, users)
	}
	if c.Prepare {
		if _, err := s.data.Again(ctx, env, users); err != nil {
			return fmt.Errorf("ready: prepare the data again: %w", err)
		}
		return nil
	}
	if c.Restart {
		if err := box.Restart(ctx, c.Component); err != nil {
			return fmt.Errorf("ready: restart again: %w", err)
		}
		return nil
	}
	if _, err := box.Exec(ctx, c.Component, credentials(users), "sh", "-c", c.Command); err != nil {
		return fmt.Errorf("ready: run again %q: %w", c.Command, err)
	}
	return nil
}

// running opens the system of the run. The containers are nil when its network is not closed.
func running(env pipeline.StageEnv) (Containers, Task, error) {
	sys, err := execution.LoadSystem(env.InputPath(execution.SystemArtifact()), nil)
	if err != nil {
		return nil, Task{}, err
	}
	rc, err := recipe.Load(env.InputPath(execution.RecipeArtifact()))
	if err != nil {
		return nil, Task{}, err
	}
	var rep seed.Report
	saved := savedRecipe(env.InputPath(execution.RecipeArtifact()))
	task := Task{Recipe: saved, Answers: saved,
		SrcDir: env.InputPath(ingest.SourceArtifact()), Framework: sys.WebFramework(), App: sys.WebComponent()}
	if err := errors.Join(readJSON(env.InputPath(seed.UsersArtifact()), &task.Users),
		readJSON(env.InputPath(seed.ReportArtifact()), &rep)); err != nil {
		return nil, Task{}, err
	}
	task.Notes = notesOf(rep)
	task.Image = saved
	for _, c := range rep.Commands {
		if !c.OK && c.Cause != "" {
			task.DataLogs = append(task.DataLogs, c.Cause)
		}
	}
	for _, c := range rc.Components {
		task.Components = append(task.Components, c.Name)
	}
	if !slices.Contains(task.Components, task.App) {
		task.Components = append(task.Components, task.App)
	}
	for _, v := range rc.Services {
		task.Components = append(task.Components, v.Name)
		if v.Kind == recipe.KindDatabase && task.Database == nil {
			task.Database = &Database{Component: v.Name, Engine: v.Engine}
		}
	}
	if sys.Network == "" {
		return nil, task, nil
	}
	return sys, task, nil
}

// savedRecipe is the recipe saved at a path.
type savedRecipe string

func (r savedRecipe) Text() string {
	data, err := os.ReadFile(string(r))
	if err != nil {
		return ""
	}
	return string(data)
}

func (r savedRecipe) Amend(operations []json.RawMessage) ([]string, bool, error) {
	return execution.Amend(string(r), operations)
}

// Saved returns the answers of the recipe.
func (r savedRecipe) Saved() map[string]string {
	rc, err := recipe.Load(string(r))
	if err != nil {
		return nil
	}
	return rc.Answers
}

// Save keeps an answer in the recipe; a password never.
func (r savedRecipe) Save(id, answer string) error {
	if strings.HasPrefix(id, PasswordQuestion) {
		return fmt.Errorf("ready: a password is never kept in the recipe (%s)", id)
	}
	rc, err := recipe.Load(string(r))
	if err != nil {
		return err
	}
	if rc.Answers == nil {
		rc.Answers = map[string]string{}
	}
	rc.Answers[id] = answer
	return recipe.Save(string(r), rc)
}

// notesOf tells the agent what the seed stage could not do.
func notesOf(rep seed.Report) []string {
	notes := slices.Clone(rep.Warnings)
	for _, c := range rep.Commands {
		if !c.OK {
			notes = append(notes, "failed: "+c.Command+": "+c.Error)
		}
	}
	if rep.Synthetic == nil {
		return notes
	}
	for _, t := range rep.Synthetic.Tables {
		if t.Skipped && t.Reason != "" && t.Reason != synth.ReasonHasRows && t.Reason != synth.ReasonFramework {
			notes = append(notes, "table "+t.Name+" got no rows: "+t.Reason)
		}
	}
	return notes
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("ready: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("ready: decode %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("ready: encode: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("ready: write %s: %w", path, err)
	}
	return nil
}

package cascade_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/cascade"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/execution/recipe"
	"github.com/camtordev/camtidev/internal/execution/sandbox"
)

const lock = "1111111111111111111111111111111111111111111111111111111111111111"

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	return root
}

func input(src string) cascade.Input {
	return cascade.Input{Key: "k", LockHash: lock,
		Target: sandbox.Target{Project: "camtidev-k", RunID: "camtidev-k", SrcDir: src, WorkDir: src + "-work"}}
}

var nodeApp = map[string]string{
	"package.json": `{"name":"x","scripts":{"start":"node server.js"}}`,
	".env.example": "SUPPORT_EMAIL=\nAPP_KEY=\n",
	"server.js":    "require('http').createServer().listen(process.env.PORT || 3000)\n",
}

func startFailure(log string) error {
	return &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: log, Err: sandbox.ErrUnhealthy}
}

// TestEJE01_ComposeFailureFallsBackToRailpack: a failing compose file is recorded and the cascade
// goes on with Railpack (CA-EJE-01.3).
func TestEJE01_ComposeFailureFallsBackToRailpack(t *testing.T) {
	files := map[string]string{"docker-compose.yml": "services:\n  web: {image: nope, ports: ['80']}\n",
		"index.html": "<h1>x</h1>"}
	l := &executiontest.Launcher{UpErrors: []error{&sandbox.Failure{Stage: sandbox.StageStart, Component: "web",
		Err: errors.New("pull access denied for nope")}}}
	res, err := cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, files)))
	require.NoError(t, err)
	require.Len(t, res.Attempts, 2)
	assert.Equal(t, "compose", res.Attempts[0].Method)
	assert.False(t, res.Attempts[0].OK)
	assert.Contains(t, res.Attempts[0].Error, "pull access denied")
	assert.Equal(t, cascade.Attempt{Method: "railpack", OK: true}, res.Attempts[1])
	assert.Equal(t, recipe.MethodRailpack, res.Recipe.Method)
	assert.Len(t, l.Stopped, 1, "the failed compose project is removed")
}

// TestEJE04_QuestionNamesVariableAndError: a start failure that names a variable without value in
// .env.example asks for it, with the error line (CA-EJE-04.1); without an answer it is a
// *QuestionError (CA-EJE-04.3).
func TestEJE04_QuestionNamesVariableAndError(t *testing.T) {
	l := &executiontest.Launcher{UpErrors: []error{startFailure("Error: missing required variable SUPPORT_EMAIL\n")}}
	res, err := cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, nodeApp)))
	var qe *cascade.QuestionError
	require.ErrorAs(t, err, &qe)
	require.ErrorIs(t, err, cascade.ErrNeedsAnswer)
	assert.Equal(t, cascade.Question{ID: "env.SUPPORT_EMAIL", Kind: cascade.KindVariable, Component: "app",
		Subject: "SUPPORT_EMAIL", Error: "Error: missing required variable SUPPORT_EMAIL"}, qe.Question)
	assert.Equal(t, []cascade.Question{qe.Question}, res.Questions)
}

// TestEJE04_AnswerKeptInRecipe: the answer goes into the recipe, and a run from that recipe asks
// nothing (CA-EJE-04.2).
func TestEJE04_AnswerKeptInRecipe(t *testing.T) {
	src := project(t, nodeApp)
	l := &executiontest.Launcher{UpErrors: []error{startFailure("missing SUPPORT_EMAIL")}}
	asker := &executiontest.Asker{Answers: map[string]string{"env.SUPPORT_EMAIL": "help@example.test"}}
	res, err := cascade.Cascade{Launcher: l, Asker: asker}.Run(context.Background(), input(src))
	require.NoError(t, err)
	assert.Len(t, asker.Asked, 1)
	assert.Equal(t, "help@example.test", res.Recipe.Answers["env.SUPPORT_EMAIL"])
	assert.Equal(t, "help@example.test", res.Recipe.Components[0].Env["SUPPORT_EMAIL"])
	assert.Equal(t, lock, res.Recipe.LockHash)

	second := &executiontest.Asker{}
	in := input(src)
	in.Previous = &res.Recipe
	res2, err := cascade.Cascade{Launcher: &executiontest.Launcher{}, Asker: second}.Run(context.Background(), in)
	require.NoError(t, err)
	assert.True(t, res2.Reused)
	assert.Empty(t, second.Asked)

	// An answers-only recipe (the non-interactive way to answer) also avoids the question.
	in.Previous = &recipe.Recipe{Version: 1, Answers: map[string]string{"env.SUPPORT_EMAIL": "x@example.test"}}
	l3 := &executiontest.Launcher{}
	res3, err := cascade.Cascade{Launcher: l3, Asker: second}.Run(context.Background(), in)
	require.NoError(t, err)
	assert.Empty(t, second.Asked)
	assert.Equal(t, "x@example.test", res3.Recipe.Components[0].Env["SUPPORT_EMAIL"])
}

func TestSameQuestionIsNotAskedTwice(t *testing.T) {
	fail := startFailure("missing SUPPORT_EMAIL")
	l := &executiontest.Launcher{UpErrors: []error{fail, fail, fail, fail}}
	asker := &executiontest.Asker{Answers: map[string]string{"env.SUPPORT_EMAIL": "wrong", "build.app": "X=1"}}
	_, err := cascade.Cascade{Launcher: l, Asker: asker}.Run(context.Background(), input(project(t, nodeApp)))
	require.ErrorIs(t, err, cascade.ErrNotStarted)
	require.Len(t, asker.Asked, 2, "once the variable has a value the next question is about the build")
	assert.Equal(t, "build.app", asker.Asked[1].ID)
	assert.Len(t, l.Started, 3)
}

// TestEJE05_ValidRecipeIsUsedAsIs: a valid recipe skips detection and its edits are respected
// (CA-EJE-05.2, CA-EJE-05.4); its failure is final.
func TestEJE05_ValidRecipeIsUsedAsIs(t *testing.T) {
	prev := recipe.Recipe{Version: 1, LockHash: lock, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Port: 9999}}}
	l := &executiontest.Launcher{}
	res, err := cascade.Cascade{Launcher: l}.Run(context.Background(), cascade.Input{Key: "k2", LockHash: lock,
		Previous: &prev, Target: sandbox.Target{SrcDir: t.TempDir()}})
	require.NoError(t, err)
	assert.True(t, res.Reused)
	assert.Equal(t, 9999, l.Started[0].Components[0].Port)
	assert.Equal(t, "k2", res.Recipe.Key)

	l = &executiontest.Launcher{UpErrors: []error{startFailure("boom")}}
	_, err = cascade.Cascade{Launcher: l}.Run(context.Background(), cascade.Input{LockHash: lock, Previous: &prev,
		Target: sandbox.Target{SrcDir: t.TempDir()}})
	require.ErrorIs(t, err, cascade.ErrNotStarted)
	assert.Len(t, l.Started, 1, "no fallback over the recipe of the dev")
}

// TestEJE05_StaleRecipeIsRevalidated (CA-EJE-05.3).
func TestEJE05_StaleRecipeIsRevalidated(t *testing.T) {
	prev := recipe.Recipe{Version: 1, LockHash: "old", Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Port: 3000}}}
	in := input(project(t, nodeApp))
	in.Previous = &prev
	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), in)
	require.NoError(t, err)
	assert.True(t, res.Revalidated)
	assert.Equal(t, lock, res.Recipe.LockHash)

	l := &executiontest.Launcher{UpErrors: []error{startFailure("boom")}}
	res, err = cascade.Cascade{Launcher: l}.Run(context.Background(), in)
	require.NoError(t, err, "a failed revalidation goes on with the cascade")
	assert.Equal(t, []string{"revalidate", "railpack"}, []string{res.Attempts[0].Method, res.Attempts[1].Method})
}

type repairer struct{ calls int }

func (r *repairer) Repair(_ context.Context, rc recipe.Recipe, _ *sandbox.Failure) (recipe.Recipe, error) {
	r.calls++
	return rc, nil
}

func TestRepairerRunsBeforeAssistedFlow(t *testing.T) {
	fail := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: "ERROR: failed to solve",
		Err: sandbox.ErrBuild}
	l := &executiontest.Launcher{BuildErrors: []error{fail, fail, fail}}
	r := &repairer{}
	_, err := cascade.Cascade{Launcher: l, Repairer: r, MaxRepairs: 2}.Run(context.Background(),
		input(project(t, nodeApp)))
	var qe *cascade.QuestionError
	require.ErrorAs(t, err, &qe)
	assert.Equal(t, 2, r.calls)
	assert.Equal(t, cascade.KindBuildVariable, qe.Question.Kind)
	assert.Equal(t, "ERROR: failed to solve", qe.Question.Error)
}

func TestTypedQuestions(t *testing.T) {
	tests := []struct {
		name    string
		failure *sandbox.Failure
		answer  string
		kind    cascade.Kind
		check   func(t *testing.T, c recipe.Component)
	}{
		{"command", &sandbox.Failure{Stage: sandbox.StagePrepare, Component: "app",
			Log: "No start command could be found"}, "node server.js", cascade.KindCommand,
			func(t *testing.T, c recipe.Component) {
				assert.Equal(t, "node server.js", c.BuildEnv["RAILPACK_START_CMD"])
			}},
		{"version", &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
			Log: "package requires node >= 22"}, "22", cascade.KindVersion,
			func(t *testing.T, c recipe.Component) { assert.Equal(t, "22", c.BuildEnv["RAILPACK_NODE_VERSION"]) }},
		{"build variables", &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
			Log: "react-scripts start failed"}, "RAILPACK_SPA_OUTPUT_DIR=build\nJAVA_HOME: /x",
			cascade.KindBuildVariable,
			func(t *testing.T, c recipe.Component) {
				assert.Equal(t, map[string]string{"RAILPACK_SPA_OUTPUT_DIR": "build", "JAVA_HOME": "/x"}, c.BuildEnv)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := &executiontest.Launcher{BuildErrors: []error{nil}, UpErrors: []error{nil}}
			if tt.failure.Stage == sandbox.StageStart {
				l.UpErrors = []error{tt.failure}
			} else {
				l.BuildErrors = []error{tt.failure}
			}
			asker := &executiontest.Asker{Answers: map[string]string{questionID(tt.kind): tt.answer}}
			res, err := cascade.Cascade{Launcher: l, Asker: asker}.Run(context.Background(), input(project(t, nodeApp)))
			require.NoError(t, err)
			require.Len(t, asker.Asked, 1)
			assert.Equal(t, tt.kind, asker.Asked[0].Kind)
			tt.check(t, res.Recipe.Components[0])
		})
	}
}

func questionID(k cascade.Kind) string {
	return map[cascade.Kind]string{cascade.KindCommand: "command.app", cascade.KindVersion: "version.app",
		cascade.KindBuildVariable: "build.app"}[k]
}

func TestServiceHintAskedBeforeBuild(t *testing.T) {
	files := map[string]string{"package.json": `{"dependencies":{"express":"4"}}`,
		"index.js": `const u = process.env.FUSEKI_URL ?? "http://localhost:3030/ds";`}
	asker := &executiontest.Asker{Answers: map[string]string{
		"service.FUSEKI_URL": "image: secoresearch/fuseki:6.1.0\nport: 3030\nurl: http://fuseki-url:3030/ds\n"}}
	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}, Asker: asker}.Run(context.Background(),
		input(project(t, files)))
	require.NoError(t, err)
	assert.Equal(t, cascade.KindService, asker.Asked[0].Kind)
	assert.Equal(t, "http://fuseki-url:3030/ds", res.Recipe.Components[0].Env["FUSEKI_URL"])
	assert.Equal(t, "secoresearch/fuseki:6.1.0", res.Recipe.Services[0].Image)
}

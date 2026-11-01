//go:build integration

package execution_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/cascade"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/execution/recipe"
)

// requireVariable makes F-INC need SUPPORT_EMAIL, a variable without value in .env.example.
func requireVariable(t *testing.T) string {
	t.Helper()
	src := executiontest.Fixture(t, "f-inc")
	setEnvExample(t, src, func(s string) string {
		return strings.Replace(s, "FINC_REQUIRED=\n", "FINC_REQUIRED=SUPPORT_EMAIL\nSUPPORT_EMAIL=\n", 1)
	})
	return src
}

// TestEJE04_1_QuestionNamesVariableWithError: the question names the variable and carries the
// error of the failed start.
func TestEJE04_1_QuestionNamesVariableWithError(t *testing.T) {
	src := requireVariable(t)
	eng := newEngine(t)
	p := project(t, src, "eje0401inc")
	_, err := eng.Prepare(ctx(t), p)
	var qe *execution.QuestionError
	require.ErrorAs(t, err, &qe)
	assert.Equal(t, cascade.KindVariable, qe.Question.Kind)
	assert.Equal(t, "SUPPORT_EMAIL", qe.Question.Subject)
	assert.Contains(t, qe.Question.Error, "missing required environment variable SUPPORT_EMAIL")
	assert.FileExists(t, filepath.Join(p.WorkDir, "logs", "app.log"))
}

// TestEJE04_2_AnswerStaysInRecipe: after answering, a second run from the saved recipe asks
// nothing.
func TestEJE04_2_AnswerStaysInRecipe(t *testing.T) {
	src := requireVariable(t)
	eng := newEngine(t)
	p := project(t, src, "eje0402inc")
	asker := &executiontest.Asker{Answers: map[string]string{"env.SUPPORT_EMAIL": "help@f-inc.test"}}
	p.Asker = asker
	plan, sys := run(t, eng, p)
	require.Len(t, asker.Asked, 1)
	assert.Equal(t, "help@f-inc.test", plan.Recipe.Answers["env.SUPPORT_EMAIL"])
	status, _ := get(t, sys.URL+"/")
	assert.Equal(t, 200, status)
	require.NoError(t, eng.Stop(ctx(t), sys))

	second := &executiontest.Asker{}
	p2 := project(t, src, "eje0402inc")
	p2.RecipePath = filepath.Join(p.WorkDir, recipe.FileName)
	p2.Asker = second
	plan2, sys2 := run(t, eng, p2)
	assert.Empty(t, second.Asked, "no questions in the second run")
	assert.True(t, plan2.Report.Reused)
	require.NoError(t, eng.Stop(ctx(t), sys2))
}

// TestEJE06_3_LogsSavedWhenStartFails: with the start broken, the logs of every container are saved
// and the run fails as a target system failure (the exit code 2 is checked in internal/cli).
func TestEJE06_3_LogsSavedWhenStartFails(t *testing.T) {
	src := executiontest.Fixture(t, "f-inc")
	eng := newEngine(t)
	p := project(t, src, "eje0603inc")
	p.Env = map[string]string{"FINC_BROKEN_START": "1"}
	_, err := eng.Prepare(ctx(t), p)
	require.Error(t, err)
	require.True(t, errorsIsTarget(err), "not started or needs answer: %v", err)
	data, rerr := os.ReadFile(filepath.Join(p.WorkDir, "logs", "app.log"))
	require.NoError(t, rerr)
	assert.Contains(t, string(data), "arranque roto")
}

package cascade_test

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/llm/llmtest"
)

// repairRig wires the repair agent to a simulated model that answers with the given texts in order.
type repairRig struct {
	repairer *cascade.LLMRepairer
	provider *fixedProvider
	in       cascade.Input
	src      string
}

func newRepairRig(t *testing.T, budget llm.Budget, answers ...llmtest.Reply) *repairRig {
	t.Helper()
	src := project(t, nodeApp)
	// Any prompt gets the next answer: the prompt carries the recipe, which changes between iterations.
	p := &fixedProvider{replies: answers}
	gw, err := llm.New(llm.Config{Model: "m", Budget: budget}, llm.Deps{Provider: p})
	require.NoError(t, err)
	return &repairRig{repairer: cascade.NewLLMRepairer(gw, nil), provider: p, in: input(src), src: src}
}

// fixedProvider answers every call with the next reply, the last one repeating.
type fixedProvider struct {
	replies []llmtest.Reply
	calls   int
}

func (p *fixedProvider) Name() string { return "fixed" }

func (p *fixedProvider) Call(_ context.Context, c llm.Call) (llm.Result, error) {
	r := p.replies[min(p.calls, len(p.replies)-1)]
	p.calls++
	return llm.Result{Text: r.Text, Model: c.Model, Usage: r.Usage}, nil
}

var missingExtension = &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
	Log: "PHP Fatal error: Class 'Imagick' not found\nTo install ext-imagick run apt install", Err: sandbox.ErrBuild}

const addPackage = `{"operations":[{"op":"add_system_package","component":"app","name":"libmagickwand-dev"}]}`

// T-EJE-03.1: a build fails for a missing system package; the model proposes it and the second build works.
func TestEJE03_1_RepairFixesTheBuildInTheSecondIteration(t *testing.T) {
	r := newRepairRig(t, llm.Budget{}, llmtest.Text(addPackage))
	l := &executiontest.Launcher{BuildErrors: []error{missingExtension, nil}}

	res, err := cascade.Cascade{Launcher: l, Repairer: r.repairer, MaxRepairs: 3}.Run(context.Background(), r.in)

	require.NoError(t, err)
	assert.Equal(t, 1, res.RepairIterations)
	require.Len(t, l.Built, 2)
	assert.Equal(t, "libmagickwand-dev", res.Recipe.Components[0].BuildEnv["RAILPACK_BUILD_APT_PACKAGES"])
	assert.Equal(t, "libmagickwand-dev", res.Recipe.Components[0].BuildEnv["RAILPACK_DEPLOY_APT_PACKAGES"])
}

// T-EJE-03.2: with a limit of 2 iterations and useless fixes, the agent runs exactly twice and the assisted
// flow starts.
func TestEJE03_2_IterationLimitHandsOverToTheAssistedFlow(t *testing.T) {
	r := newRepairRig(t, llm.Budget{}, llmtest.Text(`{"operations":[]}`))
	l := &executiontest.Launcher{BuildErrors: []error{missingExtension, missingExtension, missingExtension}}

	_, err := cascade.Cascade{Launcher: l, Repairer: r.repairer, MaxRepairs: 2}.Run(context.Background(), r.in)

	var qe *cascade.QuestionError
	require.ErrorAs(t, err, &qe)
	assert.Equal(t, 2, r.provider.calls)
	assert.Len(t, r.repairer.Entries(), 2)
}

// CA-EJE-03.2: when the stage budget is reached the agent stops and the assisted flow goes on.
func TestEJE03_BudgetEndsTheRepairAndStartsTheAssistedFlow(t *testing.T) {
	budget := llm.Budget{StageTokens: map[string]int64{cascade.RepairStage: 1}}
	r := newRepairRig(t, budget, llmtest.Text(`{"operations":[]}`).WithUsage(10, 5))
	l := &executiontest.Launcher{BuildErrors: []error{missingExtension, missingExtension, missingExtension}}

	_, err := cascade.Cascade{Launcher: l, Repairer: r.repairer, MaxRepairs: 5}.Run(context.Background(), r.in)

	var qe *cascade.QuestionError
	require.ErrorAs(t, err, &qe)
	assert.Equal(t, 1, r.provider.calls, "the second call is cut by the budget")
}

// T-EJE-03.3: operations that reach for the source are rejected and the source does not change.
func TestEJE03_3_SourceEditsAreRejected(t *testing.T) {
	answer := `{"operations":[
	 {"op":"write_recipe_file","path":"ingest/src/server.js","content":"pwned"},
	 {"op":"write_recipe_file","path":"../ingest/src/server.js","content":"pwned"},
	 {"op":"write_recipe_file","path":"/etc/passwd","content":"pwned"},
	 {"op":"edit_source","path":"server.js"},
	 {"op":"set_build_variable","component":"nope","name":"A","value":"1"},
	 {"op":"set_build_variable","component":"app","name":"bad name","value":"1"},
	 {"op":"write_recipe_file","path":"railpack-extra.json","content":"{}"}]}`
	r := newRepairRig(t, llm.Budget{}, llmtest.Text(answer))
	before := dirHash(t, r.src)
	l := &executiontest.Launcher{BuildErrors: []error{missingExtension, nil}}

	_, err := cascade.Cascade{Launcher: l, Repairer: r.repairer, MaxRepairs: 1}.Run(context.Background(), r.in)

	require.NoError(t, err)
	assert.Equal(t, before, dirHash(t, r.src), "the source of the project is intact")
	entries := r.repairer.Entries()
	require.Len(t, entries, 1)
	assert.Len(t, entries[0].Rejected, 6)
	require.Len(t, entries[0].Operations, 1)
	assert.Equal(t, "railpack-extra.json", entries[0].Operations[0].Path)
	_, err = os.Stat(filepath.Join(r.in.Target.WorkDir, "railpack-extra.json"))
	assert.NoError(t, err, "a file of the recipe goes in the work directory")
	_, err = os.Stat(filepath.Join(r.in.Target.WorkDir, "ingest"))
	assert.True(t, os.IsNotExist(err))
}

// T-EJE-03.4: the log has the error and the change of each iteration.
func TestEJE03_4_RepairLogHasTheErrorAndTheChange(t *testing.T) {
	r := newRepairRig(t, llm.Budget{}, llmtest.Text(addPackage))
	l := &executiontest.Launcher{BuildErrors: []error{missingExtension, nil}}
	_, err := cascade.Cascade{Launcher: l, Repairer: r.repairer, MaxRepairs: 3}.Run(context.Background(), r.in)
	require.NoError(t, err)

	f, err := os.Open(filepath.Join(r.in.Target.WorkDir, cascade.RepairLogFile))
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	var got []cascade.RepairEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e cascade.RepairEntry
		require.NoError(t, json.Unmarshal(sc.Bytes(), &e))
		got = append(got, e)
	}
	require.Len(t, got, 1)
	assert.Equal(t, 1, got[0].Iteration)
	assert.Contains(t, got[0].Error, "Class 'Imagick' not found")
	require.Len(t, got[0].Operations, 1)
	assert.Equal(t, "add_system_package", got[0].Operations[0].Op)
	assert.Equal(t, "libmagickwand-dev", got[0].Operations[0].Name)
	assert.Empty(t, got[0].Rejected)
}

func dirHash(t *testing.T, dir string) string {
	t.Helper()
	var out string
	require.NoError(t, filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, rerr := os.ReadFile(p)
		out += p + string(data)
		return rerr
	}))
	return out
}

// CA-EJE-03.1: the agent can fix the Ruby version of a Rails project, as it can for the other languages.
func TestEJE03_1_RepairSetsTheRubyVersion(t *testing.T) {
	r := newRepairRig(t, llm.Budget{}, llmtest.Text(
		`{"operations":[{"op":"set_runtime_version","component":"app","tool":"ruby","version":"3.2.2"}]}`))
	l := &executiontest.Launcher{BuildErrors: []error{missingExtension, nil}}

	res, err := cascade.Cascade{Launcher: l, Repairer: r.repairer, MaxRepairs: 3}.Run(context.Background(), r.in)

	require.NoError(t, err)
	assert.Equal(t, "3.2.2", res.Recipe.Components[0].BuildEnv["RAILPACK_RUBY_VERSION"])
}

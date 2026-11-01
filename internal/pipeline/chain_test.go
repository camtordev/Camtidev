package pipeline_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/pipeline/pipelinetest"
)

// Artifacts of the fake chain ingest -> analysis -> execution -> explore used by the tests.
var (
	refTree   = pipeline.ArtifactRef{Stage: "ingest", Name: "tree.json", FormatVersion: 1}
	refFacts  = pipeline.ArtifactRef{Stage: "analysis", Name: "facts.json", FormatVersion: 1}
	refRecipe = pipeline.ArtifactRef{Stage: "execution", Name: "recipe.json", FormatVersion: 1}
	refStates = pipeline.ArtifactRef{Stage: "explore", Name: "states.json", FormatVersion: 1}
)

var t0 = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

type chain struct {
	ingest, analysis, execution, explore *pipelinetest.Stage
}

func newChain() chain {
	return chain{
		ingest:    &pipelinetest.Stage{StageName: "ingest", Out: []pipeline.ArtifactRef{refTree}},
		analysis:  stageOf("analysis", refTree, refFacts),
		execution: stageOf("execution", refFacts, refRecipe),
		explore:   stageOf("explore", refRecipe, refStates),
	}
}

func stageOf(name string, in, out pipeline.ArtifactRef) *pipelinetest.Stage {
	return &pipelinetest.Stage{StageName: name, In: []pipeline.ArtifactRef{in}, Out: []pipeline.ArtifactRef{out}}
}

func (c chain) stages() []pipeline.Stage {
	return []pipeline.Stage{c.ingest, c.analysis, c.execution, c.explore}
}

func (c chain) calls() []int {
	return []int{c.ingest.Calls(), c.analysis.Calls(), c.execution.Calls(), c.explore.Calls()}
}

type harness struct {
	ws     pipeline.Workspace
	clock  *pipelinetest.Clock
	events *pipelinetest.Recorder
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), "key-1"))
	require.NoError(t, err)
	return &harness{ws: ws, clock: pipelinetest.NewClock(t0, time.Second), events: &pipelinetest.Recorder{}}
}

func (h *harness) orchestrator(t *testing.T, stages ...pipeline.Stage) *pipeline.Orchestrator {
	t.Helper()
	o, err := pipeline.New(pipeline.Config{
		Workspace: h.ws, Stages: stages, Clock: h.clock, Events: h.events, RunID: "run-test",
	})
	require.NoError(t, err)
	return o
}

// canonicalTree returns every file of the workspace except run.json and logs, keyed by relative path, to
// compare the canonical result of two runs.
func canonicalTree(t *testing.T, ws pipeline.Workspace) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(ws.Root(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(ws.Root(), p)
		if err != nil || rel == "run.json" || strings.HasPrefix(rel, "logs"+string(filepath.Separator)) {
			return err
		}
		data, err := os.ReadFile(p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	require.NoError(t, err)
	return files
}

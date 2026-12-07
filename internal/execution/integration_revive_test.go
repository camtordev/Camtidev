//go:build integration

package execution_test

import (
	"log/slog"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

// TestORQ03_ReviveRestartsSystemAfterProcessDeath covers the resume defect of docs/plan-de-implementacion.md
// B.2 with a real system: the containers are gone (the process died), and Revive starts F-CMP again from the
// recipe the stage saved, so a later stage finds it running.
func TestORQ03_ReviveRestartsSystemAfterProcessDeath(t *testing.T) {
	src := executiontest.Fixture(t, "f-cmp")
	eng := newEngine(t)
	ws, err := pipeline.NewWorkspace(t.TempDir())
	require.NoError(t, err)
	env := pipeline.StageEnv{Dir: ws.StageDir(execution.StageName), Logger: slog.Default(), Workspace: ws}
	dst := env.InputPath(ingest.SourceArtifact())
	require.NoError(t, os.MkdirAll(dst, 0o750))
	require.NoError(t, exec.Command("cp", "-a", src+"/.", dst).Run())

	p := execution.Project{Key: "orq03cmp", SrcDir: dst, WorkDir: env.Dir}
	executiontest.RemoveProject(t, execution.ProjectName(p.Key))
	_, sys := run(t, eng, p)
	require.NoError(t, eng.Stop(ctx(t), sys), "the first process dies with its containers")

	stage := execution.NewStage(eng, execution.StageOptions{})
	require.NoError(t, stage.Revive(ctx(t), env))
	t.Cleanup(func() { _ = stage.Stop(ctx(t)) })

	revived, err := os.ReadFile(env.OutputPath("system.json"))
	require.NoError(t, err)
	assert.Contains(t, string(revived), "http://127.0.0.1:")
}

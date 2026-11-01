package pipeline_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/pipeline/pipelinetest"
)

// TestNew_Validation_ExtraORQ02 checks that New refuses configurations that would break the guaranteed order
// or let names escape the workspace (HU-ORQ-02).
func TestNew_Validation_ExtraORQ02(t *testing.T) {
	ws, err := pipeline.NewWorkspace(t.TempDir())
	require.NoError(t, err)
	out := func(stage, name string, v int) []pipeline.ArtifactRef {
		return []pipeline.ArtifactRef{{Stage: stage, Name: name, FormatVersion: v}}
	}
	fake := func(name string, in, outs []pipeline.ArtifactRef) pipeline.Stage {
		return &pipelinetest.Stage{StageName: name, In: in, Out: outs}
	}
	cases := []struct {
		name   string
		ws     pipeline.Workspace
		stages []pipeline.Stage
		want   error
	}{
		{"ORQ-02/valid", ws, []pipeline.Stage{fake("ingest", nil, out("ingest", "a/b.json", 1))}, nil},
		{"ORQ-02/no workspace", pipeline.Workspace{}, []pipeline.Stage{fake("ingest", nil, nil)},
			pipeline.ErrInvalidConfig},
		{"ORQ-02/no stages", ws, nil, pipeline.ErrInvalidConfig},
		{"ORQ-02/nil stage", ws, []pipeline.Stage{nil}, pipeline.ErrInvalidConfig},
		{"ORQ-02/duplicate", ws, []pipeline.Stage{fake("seed", nil, nil), fake("seed", nil, nil)},
			pipeline.ErrInvalidConfig},
		{"ORQ-02/bad stage name", ws, []pipeline.Stage{fake("../x", nil, nil)}, pipeline.ErrInvalidName},
		{"ORQ-02/logs is reserved", ws, []pipeline.Stage{fake("logs", nil, nil)}, pipeline.ErrInvalidName},
		{"ORQ-02/output of another stage", ws, []pipeline.Stage{fake("seed", nil, out("model", "m.json", 1))},
			pipeline.ErrInvalidConfig},
		{"ORQ-02/version zero", ws, []pipeline.Stage{fake("seed", nil, out("seed", "s.json", 0))},
			pipeline.ErrInvalidName},
		{"ORQ-02/escaping name", ws, []pipeline.Stage{fake("seed", nil, out("seed", "../s.json", 1))},
			pipeline.ErrInvalidName},
		{"ORQ-02/absolute name", ws, []pipeline.Stage{fake("seed", nil, out("seed", "/s.json", 1))},
			pipeline.ErrInvalidName},
		{"ORQ-02/backslash name", ws, []pipeline.Stage{fake("seed", nil, out("seed", `a\b`, 1))},
			pipeline.ErrInvalidName},
		{"ORQ-02/reserved manifest", ws, []pipeline.Stage{fake("seed", nil, out("seed", ".manifest.json", 1))},
			pipeline.ErrInvalidName},
		{"ORQ-02/bad input", ws, []pipeline.Stage{fake("seed", out("Model", "m.json", 1), nil)},
			pipeline.ErrInvalidName},
		{"ORQ-02/input from later stage", ws, []pipeline.Stage{
			fake("explore", out("execution", "r.json", 1), nil), fake("execution", nil, out("execution", "r.json", 1)),
		}, pipeline.ErrStageOrder},
		{"ORQ-02/input from itself", ws, []pipeline.Stage{fake("seed", out("seed", "s.json", 1), nil)},
			pipeline.ErrStageOrder},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o, err := pipeline.New(pipeline.Config{Workspace: tc.ws, Stages: tc.stages})
			if tc.want == nil {
				require.NoError(t, err)
				assert.NotNil(t, o)
				return
			}
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestWorkspace_Paths_ExtraORQ01(t *testing.T) {
	cache := func() (string, error) { return "/cache", nil }
	ws, err := pipeline.DefaultWorkspace(cache, "abc123.v2_x-y")
	require.NoError(t, err)
	root := filepath.Join("/cache", "camtidev", "abc123.v2_x-y")
	assert.Equal(t, root, ws.Root())
	assert.Equal(t, "abc123.v2_x-y", ws.AnalysisKey())
	assert.Equal(t, filepath.Join(root, "explore"), ws.StageDir("explore"))
	assert.Equal(t, filepath.Join(root, "logs", "explore.log"), ws.LogPath("explore"))
	assert.Equal(t, filepath.Join(root, "run.json"), ws.StatusPath())
	ref := pipeline.ArtifactRef{Stage: "explore", Name: "a/b.json", FormatVersion: 3}
	assert.Equal(t, filepath.Join(root, "explore", "a", "b.json"), ws.ArtifactPath(ref))
	assert.Equal(t, "explore/a/b.json@v3", ref.String())
	env := pipeline.StageEnv{Dir: ws.StageDir("model"), Workspace: ws}
	assert.Equal(t, filepath.Join(root, "model", "m", "x.json"), env.OutputPath("m/x.json"))
	assert.Equal(t, ws.ArtifactPath(ref), env.InputPath(ref))

	for _, key := range []string{"", "..", ".hidden", "a/b", "a b", "ñ"} {
		_, err := pipeline.DefaultWorkspace(cache, key)
		require.ErrorIs(t, err, pipeline.ErrInvalidName, key)
	}
	boom := errors.New("no home")
	_, err = pipeline.DefaultWorkspace(func() (string, error) { return "", boom }, "k")
	require.ErrorIs(t, err, boom)
	_, err = pipeline.NewWorkspace("")
	require.ErrorIs(t, err, pipeline.ErrInvalidConfig)
}

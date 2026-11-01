package pipeline_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/pipeline/pipelinetest"
)

// TestOrchestrator_VersionedArtifacts_ExtraORQ02_1 checks CA-ORQ-02.1 with fake stages: every stage leaves its
// artifacts in the workspace with a manifest that records format version and SHA-256, without timestamps.
// Extra test: T-ORQ-02.1 itself is type I over F-LAR and is deferred (D-04).
func TestOrchestrator_VersionedArtifacts_ExtraORQ02_1(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	_, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.NoError(t, err)

	for _, s := range c.stages() {
		m, err := h.ws.ReadManifest(context.Background(), s.Name())
		require.NoError(t, err, s.Name())
		assert.Equal(t, pipeline.ManifestFormatVersion, m.FormatVersion)
		require.Len(t, m.Outputs, 1)
		out := m.Outputs[0]
		assert.Equal(t, s.Outputs()[0], out.ArtifactRef)
		data, err := os.ReadFile(h.ws.ArtifactPath(out.ArtifactRef))
		require.NoError(t, err)
		sum := sha256.Sum256(data)
		assert.Equal(t, hex.EncodeToString(sum[:]), out.SHA256)
		require.Len(t, m.Inputs, len(s.Inputs()))
	}

	other := newHarness(t)
	other.clock = pipelinetest.NewClock(t0.Add(72*time.Hour), time.Minute)
	_, err = other.orchestrator(t, newChain().stages()...).Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, canonicalTree(t, h.ws), canonicalTree(t, other.ws), "artifacts and manifests carry no time")
}

func TestOrchestrator_MissingOutput_ExtraORQ02(t *testing.T) {
	h := newHarness(t)
	c := newChain()
	c.analysis.RunFunc = func(context.Context, pipeline.StageEnv) error { return nil }
	st, err := h.orchestrator(t, c.stages()...).Run(context.Background())
	require.ErrorIs(t, err, pipeline.ErrMissingOutput)
	assert.Contains(t, err.Error(), "analysis/facts.json@v1")
	assert.Equal(t, pipeline.StateFailed, st.Stages[1].State)
	_, err = h.ws.ReadManifest(context.Background(), "analysis")
	require.ErrorIs(t, err, pipeline.ErrInvalidManifest)
	assert.Zero(t, c.execution.Calls())
}

// TestOrchestrator_DirectoryArtifact_ExtraORQ02 checks that a directory artifact is hashed as a tree: a change
// to any file inside reruns the stage.
func TestOrchestrator_DirectoryArtifact_ExtraORQ02(t *testing.T) {
	ref := pipeline.ArtifactRef{Stage: "explore", Name: "evidence", FormatVersion: 1}
	s := &pipelinetest.Stage{StageName: "explore", Out: []pipeline.ArtifactRef{ref}}
	s.RunFunc = func(_ context.Context, env pipeline.StageEnv) error {
		dir := env.OutputPath("evidence/shots")
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "home.png"), []byte("png"), 0o600)
	}
	h := newHarness(t)
	_, err := h.orchestrator(t, s).Run(context.Background())
	require.NoError(t, err)
	_, err = h.orchestrator(t, s).Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, s.Calls(), "unchanged tree is reused")

	shot := filepath.Join(h.ws.ArtifactPath(ref), "shots", "home.png")
	require.NoError(t, os.WriteFile(shot, []byte("other"), 0o600))
	_, err = h.orchestrator(t, s).Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, s.Calls(), "changed tree reruns the stage")
}

func TestWorkspace_ReadManifest_ExtraORQ02(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	_, err := h.ws.ReadManifest(ctx, "../x")
	require.ErrorIs(t, err, pipeline.ErrInvalidName)

	path := filepath.Join(h.ws.StageDir("explore"), ".manifest.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o600))
	_, err = h.ws.ReadManifest(ctx, "explore")
	require.ErrorIs(t, err, pipeline.ErrInvalidManifest)

	writeManifest(t, path, pipeline.Manifest{FormatVersion: 1, Stage: "model"})
	_, err = h.ws.ReadManifest(ctx, "explore")
	require.ErrorIs(t, err, pipeline.ErrInvalidManifest)

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	_, err = h.ws.ReadManifest(cctx, "explore")
	require.ErrorIs(t, err, context.Canceled)
}

package cli

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

func stageNames(stages []pipeline.Stage) []string {
	var out []string
	for _, s := range stages {
		out = append(out, s.Name())
	}
	return out
}

// The run ends with the brain, and the replica goes after it only when it is asked for (D-28).
func TestStagesOfTheReplica(t *testing.T) {
	g := NewGenerator(GeneratorDeps{Runner: struct{ execution.Runner }{}, Seeder: struct{ seed.Seeder }{},
		Launcher: struct{ explore.Launcher }{}})
	brain, _ := g.stages(GenerateRequest{}, ingest.Source{}, ingest.Identity{})
	names := stageNames(brain)
	require.NotEmpty(t, names)
	assert.Equal(t, brainStageName, names[len(names)-1])
	assert.NotContains(t, names, explore.StageName)

	whole, _ := g.stages(GenerateRequest{Replica: true}, ingest.Source{}, ingest.Identity{})
	assert.Equal(t, names, stageNames(whole)[:len(names)])
	assert.Equal(t, reviewStageName, whole[len(whole)-1].Name())
}

// A visit that failed is tried again in the next run; one that was done is kept.
func TestFailedVisitIsTriedAgain(t *testing.T) {
	ws := reviewWorkspace(t)
	require.NoError(t, forgetFailedVisit(ws), "without any visit there is nothing to forget")
	writeJSONFile(t, ws.ArtifactPath(lookArtifact()), look{App: &live.Result{}})
	require.NoError(t, forgetFailedVisit(ws))
	assert.FileExists(t, ws.ArtifactPath(lookArtifact()))
	writeJSONFile(t, ws.ArtifactPath(lookArtifact()), look{Why: "no browser"})
	require.NoError(t, forgetFailedVisit(ws))
	assert.NoFileExists(t, ws.ArtifactPath(lookArtifact()))
}

func TestNoReplicaIsStillNoData(t *testing.T) {
	assert.True(t, errors.Is(errNoReplica, ErrNoData))
}

package cascade

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

func serviceNames(rc recipe.Recipe) []string {
	var out []string
	for _, s := range rc.Services {
		out = append(out, s.Name)
	}
	return out
}

// T-SIM-02.2 and T-SIM-05.5 (U): a project that configures a login provider or an S3 storage gets their simulators as
// services of the sandbox, and the recipe with them is valid.
func TestDraftAddsTheLoginAndStorageSimulators(t *testing.T) {
	rep := Report{Components: []Component{{Path: ".", Language: "node", Framework: "express", Port: 3000}},
		Login: true, Storage: true}
	rc, err := draftRailpack(rep, "p")
	require.NoError(t, err)
	assert.Equal(t, []string{"oidc", "s3"}, serviceNames(rc))

	path := filepath.Join(t.TempDir(), recipe.FileName)
	require.NoError(t, recipe.Save(path, rc))
	back, err := recipe.Load(path)
	require.NoError(t, err)
	assert.Equal(t, []string{"oidc", "s3"}, serviceNames(back))
}

func TestDraftWithoutIntegrationsHasNoSimulatorServices(t *testing.T) {
	rc, err := draftRailpack(Report{Components: []Component{{Path: ".", Language: "node", Port: 3000}}}, "p")
	require.NoError(t, err)
	assert.Empty(t, serviceNames(rc))
}

package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// recordingSeeder keeps the inputs of its calls and returns a generated password and a mapping.
type recordingSeeder struct{ inputs []seed.Input }

func (r *recordingSeeder) Prepare(_ context.Context, in seed.Input) (*seed.Report, error) {
	r.inputs = append(r.inputs, in)
	user := seed.UserRecord{Role: "staff", Login: "ana", Password: "random-1", Generated: true}
	return &seed.Report{Users: []seed.UserRecord{user}}, nil
}

// CA-ORQ-03.1: a resumed run whose data stage is reused prepares the data again in the revived system, whose database
// is empty, with the credentials it had, and leaves its artifacts as they were. Before, the exploration of a resumed
// run found no records and no test users.
func TestSeedStage_ReviveFillsTheEmptyDatabase(t *testing.T) {
	ws, err := pipeline.NewWorkspace(filepath.Join(t.TempDir(), "key"))
	require.NoError(t, err)
	sysPath, rcPath := ws.ArtifactPath(execution.SystemArtifact()), ws.ArtifactPath(execution.RecipeArtifact())
	require.NoError(t, os.MkdirAll(filepath.Dir(sysPath), 0o750))
	require.NoError(t, os.WriteFile(sysPath, []byte(`{"project":"p","web":"app"}`), 0o600))
	require.NoError(t, recipe.Save(rcPath, recipe.Recipe{Version: 1, Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app", Path: ".", Port: 3000}}}))
	env := pipeline.StageEnv{Dir: ws.StageDir(seed.StageName), Workspace: ws}
	require.NoError(t, os.MkdirAll(env.Dir, 0o750))
	seeder := &recordingSeeder{}
	stage := seed.NewStage(seeder, seed.StageOptions{Commands: []string{"seed"},
		Roles: []seed.Role{{Name: "staff", Users: []seed.User{{Login: "ana"}}}}})
	require.NoError(t, stage.Run(context.Background(), env))
	before, err := os.ReadFile(env.OutputPath(seed.UsersFile))
	require.NoError(t, err)

	require.NoError(t, stage.Revive(context.Background(), env))

	require.Len(t, seeder.inputs, 2)
	assert.Equal(t, []string{"seed"}, seeder.inputs[1].Commands)
	assert.Equal(t, "random-1", seeder.inputs[1].Roles[0].Users[0].Password, "the saved password is kept")
	assert.Empty(t, seeder.inputs[0].Roles[0].Users[0].Password, "the roles of the configuration are not changed")
	after, err := os.ReadFile(env.OutputPath(seed.UsersFile))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

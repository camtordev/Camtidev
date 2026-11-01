//go:build integration

package execution_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/execution/recipe"
)

// F-LAR needs `composer install`, which cannot reach GitHub in the cloud session (BL-001); these
// tests run in CI.

func startLar(t *testing.T, key string) (*execution.Engine, execution.Project, *execution.Plan, *execution.System) {
	t.Helper()
	eng := newEngine(t)
	p := project(t, executiontest.Fixture(t, "f-lar"), key)
	plan, sys := run(t, eng, p)
	return eng, p, plan, sys
}

func execOut(t *testing.T, sys *execution.System, command ...string) string {
	t.Helper()
	out, err := sys.Exec(ctx(t), sys.Web, nil, command...)
	require.NoError(t, err, out)
	return strings.TrimSpace(out)
}

// TestEJE02_1_RailpackImageRuns: the component image is built with Railpack and its container runs.
func TestEJE02_1_RailpackImageRuns(t *testing.T) {
	_, _, plan, sys := startLar(t, "eje0201lar")
	assert.Equal(t, recipe.MethodRailpack, plan.Recipe.Method)
	image := plan.Recipe.Components[0].Image
	require.NoError(t, exec.CommandContext(ctx(t), "docker", "image", "inspect", image).Run(), image)
	status, body := get(t, sys.URL+"/login")
	assert.Equal(t, 200, status)
	assert.Contains(t, body, "Iniciar sesión")
}

// TestEJE02_2_DatabaseReachableFromApp: the database service runs in the same network and the app
// reaches it.
func TestEJE02_2_DatabaseReachableFromApp(t *testing.T) {
	_, _, plan, sys := startLar(t, "eje0202lar")
	require.NotEmpty(t, plan.Recipe.Services)
	assert.Equal(t, recipe.KindDatabase, plan.Recipe.Services[0].Kind)
	assert.Equal(t, "mysql", plan.Recipe.Services[0].Engine)
	out := execOut(t, sys, "php", "artisan", "tinker", "--execute=echo 'db='.DB::scalar('select 40+2');")
	assert.Contains(t, out, "db=42")
}

// TestEJE05_1_RecipeSavedWithKey: the recipe of a successful start is saved with the analysis key.
func TestEJE05_1_RecipeSavedWithKey(t *testing.T) {
	_, p, _, _ := startLar(t, "eje0501lar")
	saved, err := recipe.Load(filepath.Join(p.WorkDir, recipe.FileName))
	require.NoError(t, err)
	assert.Equal(t, "eje0501lar", saved.Key)
	lock, err := recipe.LockHash(p.SrcDir)
	require.NoError(t, err)
	assert.Equal(t, lock, saved.LockHash)
	assert.True(t, saved.Runnable())
}

// TestEJE05_2_SecondRunWithoutLLM: a second run with the saved recipe makes 0 calls to the
// (simulated) repair agent and asks nothing.
func TestEJE05_2_SecondRunWithoutLLM(t *testing.T) {
	eng, p, _, sys := startLar(t, "eje0502lar")
	require.NoError(t, eng.Stop(ctx(t), sys))
	repairer := &executiontest.Repairer{}
	eng2 := execution.New(execution.Deps{Patcher: executiontest.SessionPatcher(), Repairer: repairer, MaxRepairs: 3})
	p2 := p
	p2.RecipePath = filepath.Join(p.WorkDir, recipe.FileName)
	p2.WorkDir = filepath.Join(t.TempDir(), "execution")
	plan2, sys2 := run(t, eng2, p2)
	assert.Zero(t, repairer.Calls)
	assert.True(t, plan2.Report.Reused)
	assert.Empty(t, plan2.Report.Questions)
	require.NoError(t, eng2.Stop(ctx(t), sys2))
}

// TestEJE05_3_DependencyChangeRevalidates: changing composer.lock makes the recipe stale; the run
// revalidates it and saves the new lock hash. F-LAR has no lock in the repository, so the change is
// the lock that composer wrote inside the image of the first run.
func TestEJE05_3_DependencyChangeRevalidates(t *testing.T) {
	eng, p, plan, sys := startLar(t, "eje0503lar")
	lock := execOut(t, sys, "cat", "composer.lock")
	require.NoError(t, eng.Stop(ctx(t), sys))
	require.NoError(t, os.WriteFile(filepath.Join(p.SrcDir, "composer.lock"), []byte(lock+"\n"), 0o600))
	p2 := p
	p2.RecipePath = filepath.Join(p.WorkDir, recipe.FileName)
	p2.WorkDir = filepath.Join(t.TempDir(), "execution")
	plan2, sys2 := run(t, eng, p2)
	assert.True(t, plan2.Report.Revalidated)
	assert.Equal(t, "revalidate", plan2.Report.Attempts[0].Method)
	assert.NotEqual(t, plan.Recipe.LockHash, plan2.Recipe.LockHash)
	require.NoError(t, eng.Stop(ctx(t), sys2))
}

// TestEJE05_4_EditedPortIsRespected: a port changed by the dev in the recipe is used.
func TestEJE05_4_EditedPortIsRespected(t *testing.T) {
	eng, p, plan, sys := startLar(t, "eje0504lar")
	require.NoError(t, eng.Stop(ctx(t), sys))
	edited := plan.Recipe.Clone()
	edited.Components[0].Port = 8181
	path := filepath.Join(t.TempDir(), recipe.FileName)
	require.NoError(t, recipe.Save(path, edited))
	p2 := p
	p2.RecipePath = path
	p2.WorkDir = filepath.Join(t.TempDir(), "execution")
	plan2, sys2 := run(t, eng, p2)
	assert.Equal(t, 8181, plan2.Recipe.Components[0].Port)
	assert.Equal(t, "8181", execOut(t, sys2, "printenv", "PORT"))
	status, _ := get(t, sys2.URL+"/login")
	assert.Equal(t, 200, status)
	require.NoError(t, eng.Stop(ctx(t), sys2))
}

// TestEJE06_1_GeneratedEnvironment: sandbox database, a new APP_KEY and mail to the catcher.
func TestEJE06_1_GeneratedEnvironment(t *testing.T) {
	_, _, plan, sys := startLar(t, "eje0601lar")
	assert.Contains(t, sys.GeneratedEnv["app"], "APP_KEY")
	key := execOut(t, sys, "printenv", "APP_KEY")
	assert.True(t, strings.HasPrefix(key, "base64:") && len(key) == len("base64:")+44, key)
	assert.Equal(t, "db", execOut(t, sys, "printenv", "DB_HOST"))
	assert.Equal(t, "app", execOut(t, sys, "printenv", "DB_DATABASE"))
	assert.Equal(t, "mail", execOut(t, sys, "printenv", "MAIL_HOST"))
	assert.Equal(t, "1025", execOut(t, sys, "printenv", "MAIL_PORT"))
	var kinds []recipe.ServiceKind
	for _, s := range plan.Recipe.Services {
		kinds = append(kinds, s.Kind)
	}
	assert.Equal(t, []recipe.ServiceKind{recipe.KindDatabase, recipe.KindMail}, kinds)
}

// TestEJE06_2_ActiveOnlyAfterValidAnswer: the system is active only after the health path answers
// below 500.
func TestEJE06_2_ActiveOnlyAfterValidAnswer(t *testing.T) {
	_, _, plan, sys := startLar(t, "eje0602lar")
	last := plan.Report.Attempts[len(plan.Report.Attempts)-1]
	assert.True(t, last.OK)
	assert.Equal(t, "/", plan.Recipe.Health.Path)
	status, _ := get(t, sys.HealthURL)
	assert.Less(t, status, 500)
}

//go:build integration

package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution"
	"github.com/camtordev/camtidev/internal/execution/executiontest"
	"github.com/camtordev/camtidev/internal/seed"
)

// These tests build F-LAR, whose `composer install` cannot reach GitHub in the cloud session
// (BL-001); they run in CI.

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	t.Cleanup(cancel)
	return c
}

// startLar starts F-LAR, after edit changes its copy.
func startLar(t *testing.T, key string, edit func(src string)) (*execution.System, string) {
	t.Helper()
	src := executiontest.Fixture(t, "f-lar")
	if edit != nil {
		edit(src)
	}
	project := execution.ProjectName(key)
	executiontest.RemoveImages(t, project)
	executiontest.RemoveProject(t, project)
	eng := execution.New(execution.Deps{Patcher: executiontest.SessionPatcher()})
	plan, err := eng.Prepare(ctx(t), execution.Project{Key: key, SrcDir: src, WorkDir: t.TempDir()})
	require.NoError(t, err)
	sys, err := eng.Start(ctx(t), plan)
	require.NoError(t, err)
	return sys, src
}

func scalar(t *testing.T, sys *execution.System, sql string) string {
	t.Helper()
	out, err := sys.Exec(ctx(t), sys.Web, nil, "php", "artisan", "tinker",
		"--execute=echo 'v='.DB::scalar(\""+sql+"\");")
	require.NoError(t, err, out)
	_, v, _ := strings.Cut(strings.TrimSpace(out), "v=")
	return v
}

// TestDAT02_1_ProjectSeedersRun: the records created by the seeders of F-LAR exist.
func TestDAT02_1_ProjectSeedersRun(t *testing.T) {
	sys, src := startLar(t, "dat0201lar", nil)
	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src})
	require.NoError(t, err)
	assert.Equal(t, "adapter", rep.Source)
	assert.Equal(t, "5", scalar(t, sys, "select count(*) from customers where email like '%@clientes.test'"))
	assert.Equal(t, "admin", scalar(t, sys, "select role from users where email = 'admin@f-lar.test'"))
}

// TestDAT02_2_ConfiguredCommandReplacesDetected: the seed command of config.yml runs, not the
// detected DatabaseSeeder.
func TestDAT02_2_ConfiguredCommandReplacesDetected(t *testing.T) {
	sys, src := startLar(t, "dat0202lar", nil)
	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src,
		Commands: []string{"php artisan db:seed --class=DemoSeeder --force"}})
	require.NoError(t, err)
	assert.Equal(t, "config", rep.Source)
	assert.Equal(t, "1", scalar(t, sys, "select count(*) from customers where email = 'demo@clientes.test'"))
	assert.Equal(t, "0", scalar(t, sys, "select count(*) from customers where email = 'ana.torres@clientes.test'"))
}

// TestDAT02_3_BrokenSeederOffersToContinue: a failing seeder is reported and continuing is offered.
func TestDAT02_3_BrokenSeederOffersToContinue(t *testing.T) {
	sys, src := startLar(t, "dat0203lar", func(src string) {
		path := filepath.Join(src, "database", "seeders", "CustomerSeeder.php")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		broken := strings.Replace(string(data), "$customers = [",
			"throw new \\RuntimeException('seeder roto a propósito');\n        $customers = [", 1)
		require.NoError(t, os.WriteFile(path, []byte(broken), 0o600))
	})
	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src})
	require.ErrorIs(t, err, seed.ErrSeedFailed)
	require.ErrorIs(t, err, execution.ErrNeedsAnswer)
	require.Len(t, rep.Questions, 1)
	assert.Equal(t, []string{seed.AnswerContinue, seed.AnswerStop}, rep.Questions[0].Options)
	assert.Contains(t, rep.Commands[len(rep.Commands)-1].Error+rep.Questions[0].Error, "seeder roto")
}

func roles(admin, staff string) []seed.Role {
	return []seed.Role{
		{Name: "admin", Users: []seed.User{{Login: "qa-admin@f-lar.test", Password: admin}}},
		{Name: "staff", Users: []seed.User{{Login: "qa-staff@f-lar.test", Password: staff}}},
	}
}

// TestDAT04_1_OneUserPerRole: with 2 roles, 2 users exist, one per role.
func TestDAT04_1_OneUserPerRole(t *testing.T) {
	sys, src := startLar(t, "dat0401lar", nil)
	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src, Roles: roles("", "")})
	require.NoError(t, err)
	require.Len(t, rep.Users, 2)
	assert.True(t, rep.Users[0].Generated)
	assert.Equal(t, "admin", scalar(t, sys, "select role from users where email = 'qa-admin@f-lar.test'"))
	assert.Equal(t, "staff", scalar(t, sys, "select role from users where email = 'qa-staff@f-lar.test'"))
}

// TestDAT04_3_DeclaredCredentialsAreUsed: the credentials of config.yml log in.
func TestDAT04_3_DeclaredCredentialsAreUsed(t *testing.T) {
	sys, src := startLar(t, "dat0403lar", nil)
	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src,
		Roles: roles("Admin-Pass-1", "Staff-Pass-1")})
	require.NoError(t, err)
	assert.False(t, rep.Users[0].Generated)
	out, err := sys.Exec(ctx(t), sys.Web, nil, "php", "artisan", "tinker", "--execute=echo 'ok='.(int) "+
		"Auth::validate(['email' => 'qa-staff@f-lar.test', 'password' => 'Staff-Pass-1']);")
	require.NoError(t, err, out)
	assert.Contains(t, out, "ok=1")
}

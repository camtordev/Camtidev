package seed_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/seed"
)

type call struct {
	component string
	env       map[string]string
	command   []string
}

// fakeSystem records commands; fail makes the commands that contain it fail.
type fakeSystem struct {
	framework string
	fail      string
	calls     []call
}

func (f *fakeSystem) Exec(_ context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	f.calls = append(f.calls, call{comp, env, cmd})
	joined := strings.Join(cmd, " ")
	if f.fail != "" && strings.Contains(joined, f.fail) {
		return "Seeding database.\nSQLSTATE[23000]: Integrity constraint violation", errors.New("exit status 1")
	}
	if strings.Contains(joined, "tinker") {
		return "bunji-user-ok", nil
	}
	return "done", nil
}

func (f *fakeSystem) WebComponent() string { return "app" }
func (f *fakeSystem) WebFramework() string { return f.framework }

func (f *fakeSystem) shell() []string {
	var out []string
	for _, c := range f.calls {
		if len(c.command) == 3 && c.command[0] == "sh" {
			out = append(out, c.command[2])
		}
	}
	return out
}

func laravelSrc(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	p := filepath.Join(src, "database", "seeders", "DatabaseSeeder.php")
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
	require.NoError(t, os.WriteFile(p, []byte("<?php"), 0o600))
	return src
}

func TestDAT02_DetectedLaravelSeeders(t *testing.T) {
	sys := &fakeSystem{framework: "laravel"}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t)})
	require.NoError(t, err)
	assert.Equal(t, []string{"php artisan migrate --force", "php artisan db:seed --force"}, sys.shell())
	assert.Equal(t, "adapter", rep.Source)
}

// TestDAT02_ConfigCommandsReplaceDetected (CA-DAT-02.2).
func TestDAT02_ConfigCommandsReplaceDetected(t *testing.T) {
	sys := &fakeSystem{framework: "laravel"}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t),
		Commands: []string{"php artisan db:seed --class=DemoSeeder --force"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"php artisan db:seed --class=DemoSeeder --force"}, sys.shell())
	assert.Equal(t, "config", rep.Source)
}

// TestDAT02_FailingSeederOffersToContinue (CA-DAT-02.3).
func TestDAT02_FailingSeederOffersToContinue(t *testing.T) {
	sys := &fakeSystem{framework: "laravel", fail: "db:seed"}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t)})
	require.ErrorIs(t, err, seed.ErrSeedFailed)
	require.ErrorIs(t, err, execution.ErrNeedsAnswer)
	require.Len(t, rep.Questions, 1)
	q := rep.Questions[0]
	assert.Equal(t, seed.ContinueID, q.ID)
	assert.Equal(t, []string{"continue", "stop"}, q.Options)
	assert.Equal(t, "SQLSTATE[23000]: Integrity constraint violation", q.Error)

	asker := &executiontest.Asker{Answers: map[string]string{seed.ContinueID: "continue"}}
	rep, err = seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t),
		Asker: asker})
	require.NoError(t, err)
	assert.True(t, rep.Continued)

	rep, err = seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t),
		Answers: map[string]string{seed.ContinueID: "stop"}})
	require.ErrorIs(t, err, seed.ErrSeedFailed)
	assert.False(t, rep.Continued)
}

// TestDAT04_UsersPerRole creates one user per declared user with the framework mechanism
// (CA-DAT-04.1); declared credentials are used, an empty password is generated (CA-DAT-04.3).
func TestDAT04_UsersPerRole(t *testing.T) {
	sys := &fakeSystem{framework: "laravel"}
	roles := []seed.Role{
		{Name: "admin", Users: []seed.User{{Login: "admin@f-lar.test", Password: "secret-admin"}}},
		{Name: "staff", Users: []seed.User{{Login: "staff@f-lar.test"}}},
	}
	random := bytes.NewReader(bytes.Repeat([]byte{0xab}, 12))
	rep, err := seed.New(seed.Deps{Random: random}).Prepare(context.Background(),
		seed.Input{System: sys, SrcDir: t.TempDir(), Commands: []string{"true"}, Roles: roles})
	require.NoError(t, err)
	assert.Equal(t, []seed.UserRecord{
		{Role: "admin", Login: "admin@f-lar.test", Password: "secret-admin"},
		{Role: "staff", Login: "staff@f-lar.test", Password: "abababababababababababab", Generated: true},
	}, rep.Users)
	var users []call
	for _, c := range sys.calls {
		if c.command[0] == "php" {
			users = append(users, c)
		}
	}
	require.Len(t, users, 2)
	assert.Equal(t, map[string]string{"BUNJI_LOGIN": "admin@f-lar.test", "BUNJI_PASSWORD": "secret-admin",
		"BUNJI_ROLE": "admin", "BUNJI_NAME": "admin"}, users[0].env)
	assert.NotContains(t, strings.Join(users[0].command, " "), "secret-admin", "credentials travel as variables")
	assert.Contains(t, users[0].command[3], "Hash::make", "the password gets the hash of the framework")
}

func TestUsersWithoutAdapterAreReported(t *testing.T) {
	sys := &fakeSystem{framework: "spring"}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir(),
		Roles: []seed.Role{{Name: "admin", Users: []seed.User{{Login: "a@x.test", Password: "p"}}}}})
	require.NoError(t, err)
	assert.Empty(t, sys.calls)
	assert.Len(t, rep.Warnings, 1)
	assert.Len(t, rep.Users, 1)
}

// CA-DAT-02.3, D-24: with nobody to answer, a run that can generate data goes on without the broken seeder of the
// project and says so; whoever is there still decides.
func TestDAT02_3_FailingSeederWithNobodyToAnswer(t *testing.T) {
	sys := &fakeSystem{framework: "laravel", fail: "db:seed"}
	in := seed.Input{System: sys, SrcDir: laravelSrc(t), Synthetic: &seed.Synthetic{Seed: 1, Lang: "es"}}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)

	require.NoError(t, err)
	assert.True(t, rep.Continued)
	require.Len(t, rep.Questions, 1)
	assert.Contains(t, strings.Join(rep.Warnings, "\n"), "seeder failed, continued without its data")

	in.Asker = &executiontest.Asker{Answers: map[string]string{seed.ContinueID: "stop"}}
	_, err = seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.ErrorIs(t, err, seed.ErrSeedFailed)
}

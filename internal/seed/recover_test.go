package seed_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// earlySystem is a project whose command of data needs the tables, or the confirmation of production.
type earlySystem struct {
	framework, migrate string
	migrated           bool
	commands           []string
}

func (e *earlySystem) Exec(_ context.Context, _ string, _ map[string]string, cmd ...string) (string, error) {
	line := strings.Join(cmd, " ")
	e.commands = append(e.commands, line)
	switch {
	case strings.Contains(line, e.migrate):
		e.migrated = true
		return "a later migration fails", errors.New("exit status 1") // the tables are there
	case strings.Contains(line, "migrate --seed") && !strings.Contains(line, "--force"):
		return "   WARN  Command cancelled.", errors.New("exit status 1")
	case strings.Contains(line, "migrate --seed"):
		e.migrated = true
	case strings.Contains(line, "shop:demo") && !strings.Contains(line, "--force"):
		return "ERROR  Refusing to run in production. Pass --force if you really mean it.", errors.New("exit status 1")
	case strings.Contains(line, "seed") && !e.migrated:
		return "SQLSTATE[42S02]: Base table or view not found: 1146 Table 'app.users' doesn't exist\n" +
			`relation "User" does not exist`, errors.New("exit status 1")
	}
	return "", nil
}

func (e *earlySystem) WebComponent() string { return "app" }
func (e *earlySystem) WebFramework() string { return e.framework }

// HU-DAT-02 (E-115): a command of the dev that ran before the tables existed is repeated after the migrations of the
// project, and one that Laravel cancelled waiting for a confirmation is repeated with --force. A command that works is
// run as it is.
func TestDAT02_CommandOfDataTooSoon(t *testing.T) {
	prisma := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(prisma, "prisma", "migrations", "001"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(prisma, "prisma", "schema.prisma"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(prisma, "prisma", "migrations", "001", "migration.sql"), nil, 0o600))
	for name, c := range map[string]struct {
		sys     *earlySystem
		src     string
		command string
		want    string
	}{
		"laravel without tables": {&earlySystem{framework: "laravel", migrate: "php artisan migrate --force"}, "",
			"php artisan db:seed", "php artisan db:seed"},
		"laravel in production": {&earlySystem{framework: "laravel", migrate: "never"}, "",
			"php artisan migrate --seed", "php artisan migrate --seed --force"},
		"laravel command that asks for the option": {&earlySystem{framework: "laravel", migrate: "never"}, "",
			"php artisan shop:demo", "php artisan shop:demo --force"},
		"prisma": {&earlySystem{framework: "express", migrate: "prisma migrate deploy"}, prisma,
			"npm run seed", "npm run seed"},
	} {
		src := c.src
		if src == "" {
			src = t.TempDir()
		}
		rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: c.sys, SrcDir: src,
			Commands: []string{c.command}})

		require.NoError(t, err, name)
		require.NotEmpty(t, rep.Commands, name)
		assert.True(t, rep.Commands[len(rep.Commands)-1].OK, name)
		assert.Equal(t, "sh -c "+c.want, c.sys.commands[len(c.sys.commands)-1], name)
	}

	sys := &earlySystem{framework: "laravel", migrate: "php artisan migrate --force", migrated: true}
	_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir(),
		Commands: []string{"php artisan db:seed"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"sh -c php artisan db:seed"}, sys.commands, "nothing else when it works")
}

// HU-DAT-02 (E-115): without migrations that Bunji knows, the failure is the one of the command.
func TestDAT02_NoMigrationsToRunFirst(t *testing.T) {
	sys := &earlySystem{framework: "express", migrate: "never"}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir(),
		Commands: []string{"npm run seed"}})
	require.ErrorIs(t, err, seed.ErrSeedFailed)
	assert.Len(t, sys.commands, 1)
	assert.Contains(t, rep.Commands[0].Cause, "1146 Table", "the cause above the last line is kept (E-117)")
}

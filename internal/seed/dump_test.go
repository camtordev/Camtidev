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

// dumpSystem is a project without migrations: its database has no tables until a file is loaded.
type dumpSystem struct {
	fakeSystem
	output string
	loaded bool
	ready  bool // the database has tables from the start
	// session is set when the application created only the table of its sessions.
	session bool
}

func (d *dumpSystem) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	joined := strings.Join(cmd, " ")
	switch {
	case strings.Contains(joined, "information_schema"):
		if d.loaded || d.ready {
			return "users\tid\tint\tNO\tPRI\n", nil
		}
		if d.session {
			return "sessions\tsession_id\tvarchar(128)\tNO\tPRI\n", nil
		}
		return "", nil
	case strings.Contains(joined, "gzip -dc"):
		d.loaded = true
		return d.output, nil
	}
	return d.fakeSystem.Exec(ctx, comp, env, cmd...)
}

type fakeWeb struct {
	failing  bool
	broken   error
	restarts int
}

func (w *fakeWeb) Failing(context.Context) bool { return w.failing }

func (w *fakeWeb) Restart(context.Context) error {
	w.restarts++
	w.failing = w.failing && w.broken != nil
	return w.broken
}

func dumpProject(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(src, "doc"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(src, "doc", "app.sql"),
		[]byte("CREATE TABLE users (id INT PRIMARY KEY);"), 0o600))
	return src
}

func dumpInput(t *testing.T, sys seed.System) seed.Input {
	t.Helper()
	return seed.Input{System: sys, SrcDir: dumpProject(t),
		Database: &seed.Database{Service: "db", Engine: "mysql"},
		Roles:    []seed.Role{{Name: "admin", Users: []seed.User{{Login: "admin", Password: "000000"}}}}}
}

// HU-DAT-01 (CA-DAT-01.1): a project whose README tells to import a file gets its tables from it. The report names the
// file, the statements that failed do not stop the stage, and nobody asks to create a user that came with the data.
func TestDAT01_1_TheSQLFileOfTheProjectIsLoaded(t *testing.T) {
	sys := &dumpSystem{fakeSystem: fakeSystem{framework: "spring"},
		output: "mysql: [Warning] Using a password\nERROR 1146 (42S02) at line 9: Table 'app.x' doesn't exist\n"}
	web := &fakeWeb{}
	in := dumpInput(t, sys)
	in.Web = web

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, &seed.DumpReport{Files: []string{"doc/app.sql"}, Tables: 1, Failed: 1}, rep.Dump)
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "doc/app.sql: 1 statements failed")
	assert.Contains(t, rep.Warnings[0], "Table 'app.x' doesn't exist")
	assert.Zero(t, web.restarts)
	require.NotNil(t, rep.Schema)
	assert.Len(t, rep.Users, 1)
}

// HU-DAT-01: a database that already has tables stays as it is.
func TestDAT01_1_ADatabaseWithTablesIsNotLoaded(t *testing.T) {
	sys := &dumpSystem{fakeSystem: fakeSystem{framework: "spring"}, ready: true}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), dumpInput(t, sys))
	require.NoError(t, err)
	assert.Nil(t, rep.Dump)
	assert.False(t, sys.loaded)
}

// HU-DAT-01: the file comes before the commands of the dev that need its tables, and gives way to the ones that load it
// themselves.
func TestDAT01_1_TheFileComesBeforeTheCommands(t *testing.T) {
	for command, before := range map[string]bool{"node seed.js": true, "mysql app < doc/app.sql": false} {
		sys := &dumpSystem{fakeSystem: fakeSystem{framework: "express"}}
		in := dumpInput(t, sys)
		in.Commands = []string{command}
		seen := false
		in.System = &watchSystem{dumpSystem: sys, command: command, seen: func() { seen = sys.loaded }}
		_, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)
		require.NoError(t, err)
		assert.Equal(t, before, seen, command)
	}
}

// watchSystem calls seen when command runs.
type watchSystem struct {
	*dumpSystem
	command string
	seen    func()
}

func (w *watchSystem) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	if cmd[len(cmd)-1] == w.command {
		w.seen()
	}
	return w.dumpSystem.Exec(ctx, comp, env, cmd...)
}

// HU-DAT-01: an application that kept its failure from when it had no tables starts again; one that cannot is told in
// the report.
func TestDAT01_1_AnApplicationThatKeepsFailingStartsAgain(t *testing.T) {
	for _, broken := range []error{nil, errors.New("no container")} {
		in := dumpInput(t, &dumpSystem{fakeSystem: fakeSystem{framework: "spring"}})
		web := &fakeWeb{failing: true, broken: broken}
		in.Web = web
		rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)
		require.NoError(t, err)
		assert.Equal(t, 1, web.restarts)
		assert.Equal(t, broken == nil, rep.Dump.Restarted)
		assert.Equal(t, broken != nil, strings.Contains(strings.Join(rep.Warnings, "\n"), "no container"))
	}
}

// HU-DAT-04: the users of a project that brought its data are in it; only a password that nobody declared is missing.
func TestDAT04_UsersOfTheDataOfTheProject(t *testing.T) {
	in := dumpInput(t, &dumpSystem{fakeSystem: fakeSystem{framework: "spring"}})
	in.Roles[0].Users[0].Password = ""
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err)
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "declare its password")

	in = seed.Input{System: &fakeSystem{framework: "flask"}, SrcDir: t.TempDir(), Commands: []string{"python fill.py"},
		Roles: in.Roles}
	in.Roles[0].Users[0].Password = "p"
	rep, err = seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err)
	assert.Empty(t, rep.Warnings)
}

// CA-DAT-01.1: the table that the store of the sessions creates by itself does not mean that the application has its
// own (wde-online-shop).
func TestDAT01_1_LoadedBesideTheTableOfTheSessions(t *testing.T) {
	sys := &dumpSystem{fakeSystem: fakeSystem{framework: "express"}, session: true}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), dumpInput(t, sys))

	require.NoError(t, err)
	assert.True(t, sys.loaded)
	require.NotNil(t, rep.Dump)
	assert.Equal(t, []string{"doc/app.sql"}, rep.Dump.Files)
}

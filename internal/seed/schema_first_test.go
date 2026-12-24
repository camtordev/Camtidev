package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// CA-DAT-01.1, CA-DAT-02.2: the tables of Django, Rails and Flask-Migrate exist before the commands of config.yml,
// which replace the seeders, not the migrations; a failure is a warning.
func TestDAT01_1_TablesExistBeforeTheCommandsOfTheDev(t *testing.T) {
	flask := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(flask, "migrations"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(flask, "migrations", "env.py"), nil, 0o600))
	for framework, c := range map[string]struct{ src, want string }{
		"django": {t.TempDir(), "manage.py migrate"}, "rails": {t.TempDir(), "db:prepare"},
		"flask": {flask, "db upgrade"},
	} {
		sys := &fakeSystem{framework: framework, fail: c.want}

		rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: c.src,
			Commands: []string{"load-users"}})

		require.NoError(t, err, framework)
		require.Len(t, sys.shell(), 2, framework)
		assert.Contains(t, sys.shell()[0], c.want)
		assert.Equal(t, "load-users", sys.shell()[1])
		require.NotEmpty(t, rep.Warnings)
		assert.Contains(t, rep.Warnings[0], "migrations not applied")
	}
	sys := &fakeSystem{framework: "flask"}
	_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir()})
	require.NoError(t, err)
	assert.Empty(t, sys.shell(), "a Flask application without Flask-Migrate has no migrations")
}

// CA-DAT-04.1: Django gets its test user from its own user model; when that model asks for more data the run goes on.
func TestDAT04_1_DjangoUser(t *testing.T) {
	sys := &fakeSystem{framework: "django"}
	roles := []seed.Role{{Name: "admin", Users: []seed.User{{Login: "ana@example.com", Password: "x"}}}}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: t.TempDir(),
		Roles: roles})

	require.NoError(t, err)
	last := sys.calls[len(sys.calls)-1]
	assert.Contains(t, last.command[2], "get_user_model")
	assert.NotContains(t, last.command[2], "ana@example.com", "the values go in the environment, never in the command")
	assert.Len(t, rep.Users, 1)
	assert.Contains(t, rep.Warnings[0], "ana@example.com", "the fake did not confirm the user")
}

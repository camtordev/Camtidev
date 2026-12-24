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

func flaskSrc(t *testing.T, file, code string) string {
	t.Helper()
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, file), []byte(code), 0o600))
	return src
}

// CA-DAT-01.1: a Flask application with Flask-SQLAlchemy and without migrations gets the tables of its models before
// the commands of the dev; a failure is a warning.
func TestDAT01_1_TablesOfFlaskWithoutMigrations(t *testing.T) {
	src := flaskSrc(t, "app.py", "from flask import Flask\nfrom flask_sqlalchemy import SQLAlchemy\n"+
		"app = Flask(__name__)\n")
	for name, c := range map[string]struct {
		fail     string
		warnings int
	}{"created": {"", 0}, "failed": {"create_all", 1}} {
		sys := &fakeSystem{framework: "flask", fail: c.fail}

		rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: src,
			Commands: []string{"load-users"}})

		require.NoError(t, err, name)
		require.Len(t, sys.shell(), 2, name)
		assert.Contains(t, sys.shell()[0], "db.create_all()", name)
		assert.Equal(t, "app", sys.calls[0].env["BUNJI_FLASK_APP"], name)
		assert.Equal(t, "load-users", sys.shell()[1], name)
		require.Len(t, rep.Commands, 2, name)
		assert.Equal(t, seed.CommandRun{Command: "flask-sqlalchemy create_all", OK: c.fail == "",
			Error: rep.Commands[0].Error}, rep.Commands[0], name)
		assert.Len(t, rep.Warnings, c.warnings, name)
	}
}

// CA-DAT-01.1: without Flask-SQLAlchemy there are no models to create the tables from.
func TestDAT01_1_FlaskWithoutSQLAlchemy(t *testing.T) {
	sys := &fakeSystem{framework: "flask"}

	_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys,
		SrcDir: flaskSrc(t, "app.py", "# from flask_sqlalchemy import SQLAlchemy\n")})

	require.NoError(t, err)
	assert.Empty(t, sys.shell())
}

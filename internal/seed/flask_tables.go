package seed

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
)

// flaskTablesName is how the report names the creation of the tables of Flask-SQLAlchemy.
const flaskTablesName = "flask-sqlalchemy create_all"

// envFlaskApp carries the application that the code shows, for the projects that start without FLASK_APP.
const envFlaskApp = "BUNJI_FLASK_APP"

// flaskTables creates the tables of the models when the database of the application has none, whether it is the service
// of the sandbox or a SQLite file. It loads the application as the flask command does, so that a file without a guard
// around app.run() does not start another server. The tables are the ones that the application sees, with its own
// connection. It leaves without waiting for the threads that the application started.
const flaskTables = inVenv + `python -c "
import os, sys, traceback
os.environ['FLASK_RUN_FROM_CLI'] = 'true'
sys.path.insert(0, os.getcwd())
def load():
    from flask.cli import ScriptInfo
    last = None
    for name in (os.environ.get('FLASK_APP'), os.environ.get('` + envFlaskApp + `'), None, 'main.py', 'run.py'):
        try:
            return ScriptInfo(app_import_path=name or None).load_app()
        except (Exception, SystemExit) as e:
            last = last or e
    raise last
def create():
    from sqlalchemy import inspect
    app = load()
    with app.app_context():
        found = app.extensions['sqlalchemy']
        db = getattr(found, 'db', found)
        if inspect(db.engine).get_table_names():
            return 'bunji-tables-exist'
        db.create_all()
        names = inspect(db.engine).get_table_names()
        if not names:
            raise RuntimeError('the application has no models')
        return 'bunji-tables-created %d' % len(names)
code = 0
try:
    print(create())
except BaseException:
    traceback.print_exc()
    code = 1
sys.stdout.flush()
sys.stderr.flush()
os._exit(code)
"`

// createFlaskTables gives its tables to a Flask application that uses Flask-SQLAlchemy without migrations: its author
// creates them by hand, once, in a Python shell. A failure is a warning, as for the migrations.
func (p *Preparer) createFlaskTables(ctx context.Context, in Input, rep *Report) {
	dir := webDir(in)
	if exists(filepath.Join(dir, "migrations", "env.py")) || !usesFlaskSQLAlchemy(dir) {
		return
	}
	env := map[string]string{envFlaskApp: pysource.Read(dir).FlaskApp()}
	out, err := in.System.Exec(ctx, in.System.WebComponent(), env, "sh", "-c", flaskTables)
	if err == nil && strings.Contains(out, "bunji-tables-exist") {
		return
	}
	run := CommandRun{Command: flaskTablesName, OK: err == nil}
	if err != nil {
		run.Error = lastLine(out, err)
		rep.Warnings = append(rep.Warnings, "tables not created: "+run.Error)
		p.deps.Logger.WarnContext(ctx, "tables not created", "error", run.Error)
	} else {
		p.deps.Logger.InfoContext(ctx, "tables created", "framework", "flask")
	}
	rep.Commands = append(rep.Commands, run)
}

// webDir returns the folder of the source copy where the web component is.
func webDir(in Input) string {
	if at, ok := in.System.(located); ok {
		return filepath.Join(in.SrcDir, filepath.FromSlash(at.WebFolder()))
	}
	return in.SrcDir
}

// flaskSQLAlchemy matches the import of Flask-SQLAlchemy, also with the name it had in old projects.
var flaskSQLAlchemy = regexp.MustCompile(`(?m)^\s*(?:from|import)\s+flask(?:_|\.ext\.)sqlalchemy\b`)

// notCode are the folders without code of the application.
var notCode = []string{".git", ".venv", "venv", "env", "node_modules", "site-packages"}

// usesFlaskSQLAlchemy reports whether some file of the project at dir imports Flask-SQLAlchemy.
func usesFlaskSQLAlchemy(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		if d.IsDir() && slices.Contains(notCode, d.Name()) {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || filepath.Ext(p) != ".py" {
			return nil
		}
		if data, err := os.ReadFile(p); err == nil && flaskSQLAlchemy.Match(data) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

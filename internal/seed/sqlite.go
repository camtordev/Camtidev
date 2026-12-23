package seed

import (
	"context"
	"fmt"
)

// Clients that open a SQLite file inside the web component.
const (
	toolSQLite3 = "sqlite3"
	toolPython  = "python3"
)

// Variables that carry the file and the statement, so neither appears in the command line.
const (
	envSQLiteFile = "BUNJI_SQLITE_FILE"
	envSQL        = "BUNJI_SQL"
)

// sqlite3Client runs one statement with the sqlite3 shell: tab separated, no headers, NULL as an empty field.
const sqlite3Client = `exec sqlite3 -batch -bail -noheader -separator "$(printf '\t')" -cmd '.timeout 30000' ` +
	`"$` + envSQLiteFile + `" "$` + envSQL + `"`

// pythonClient runs one statement with the sqlite3 module of the standard library, with the same output.
const pythonClient = "import os, sqlite3\n" +
	"c = sqlite3.connect(os.environ['" + envSQLiteFile + "'], timeout=30)\n" +
	"for r in c.execute(os.environ['" + envSQL + "']).fetchall():\n" +
	"    print('\\t'.join('' if v is None else str(v) for v in r))\n" +
	"c.commit()\n"

// sqliteRunner runs SQL on the SQLite file of the web component with the client found there. Foreign keys are not
// enforced, as SQLite does by default and as most applications open it: a key left on a table that no longer exists
// (old Django on recent SQLite) would reject every row. The generator draws every key from an existing parent row.
type sqliteRunner struct {
	sys       System
	component string
	file      string
	tool      string
}

func (r sqliteRunner) Query(ctx context.Context, sql string) (string, error) {
	env := map[string]string{envSQLiteFile: r.file, envSQL: sql}
	cmd := []string{toolPython, "-c", pythonClient}
	if r.tool == toolSQLite3 {
		cmd = []string{"sh", "-c", sqlite3Client}
	} else {
		env["PYTHONIOENCODING"] = "utf-8"
	}
	out, err := r.sys.Exec(ctx, r.component, env, cmd...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", lastLine(out, nil), err)
	}
	return out, nil
}

// userTablesQuery counts the tables of the application in a SQLite file.
const userTablesQuery = "SELECT count(*) FROM sqlite_master WHERE type='table' AND substr(name,1,7)<>'sqlite_'"

// hasUserTables says whether file is a SQLite database with tables; a file that is not one fails the query.
func (r sqliteRunner) hasUserTables(ctx context.Context, file string) bool {
	r.file = file
	out, err := r.Query(ctx, userTablesQuery)
	if err != nil {
		return false
	}
	rs := splitLines(out)
	return len(rs) == 1 && rs[0] != "0"
}

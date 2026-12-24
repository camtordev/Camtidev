package seed

import (
	"context"
	"fmt"
)

// Clients that open a SQLite file inside the web component.
const (
	toolSQLite3 = "sqlite3"
	toolPython  = "python3"
	toolPHP     = "php"
	toolNode    = "node"
	toolRuby    = "ruby"
)

// Variables that carry the file and the statement, so neither appears in the command line.
const (
	envSQLiteFile = "BUNJI_SQLITE_FILE"
	envSQL        = "BUNJI_SQL"
	envSQLiteCopy = "BUNJI_SQLITE_COPY"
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

// phpClient runs one statement with the SQLite extension of PHP, which its official images have.
const phpClient = `$c = new SQLite3(getenv("` + envSQLiteFile + `")); $c->enableExceptions(true); ` +
	`$c->busyTimeout(30000); $r = $c->query(getenv("` + envSQL + `")); ` +
	`while ($r->numColumns() > 0 && $row = $r->fetchArray(SQLITE3_NUM)) { echo implode("\t", $row), "\n"; }`

// nodeClient runs one statement with the SQLite of Node, which it has since version 22.
const nodeClient = `const {DatabaseSync} = require("node:sqlite"); ` +
	`const c = new DatabaseSync(process.env.` + envSQLiteFile + `); ` +
	`c.exec("PRAGMA busy_timeout=30000; PRAGMA foreign_keys=OFF"); ` +
	`const s = c.prepare(process.env.` + envSQL + `); ` +
	`const rows = /^\s*(select|pragma|with)/i.test(process.env.` + envSQL + `) ` +
	`? (s.setReturnArrays(true), s.all()) : (s.run(), []); ` +
	`for (const r of rows) console.log(r.map((v) => v === null ? "" : String(v)).join("\t"));`

// rubyClient runs one statement with the gem of the application, which Bundler finds.
const rubyClient = `require "sqlite3"; c = SQLite3::Database.new(ENV["` + envSQLiteFile + `"]); ` +
	`c.busy_timeout(30000); c.execute(ENV["` + envSQL + `"]).each { |r| puts r.to_a.map(&:to_s).join("\t") }`

// Copies of a SQLite file with the backup of SQLite itself, which is safe while the application has it open, in both
// directions.
var sqliteCopies = map[string][]string{
	toolSQLite3: {"sh", "-c", `exec sqlite3 -batch -bail -cmd '.timeout 30000' "$` + envSQLiteFile + `" ".backup '$` +
		envSQLiteCopy + `'"`},
	toolPython: {toolPython, "-c", "import os, sqlite3\n" +
		"a = sqlite3.connect(os.environ['" + envSQLiteFile + "'], timeout=30)\n" +
		"b = sqlite3.connect(os.environ['" + envSQLiteCopy + "'], timeout=30)\n" +
		"a.backup(b)\nb.close()\n"},
	toolPHP: {toolPHP, "-r", `$a = new SQLite3(getenv("` + envSQLiteFile + `")); $b = new SQLite3(getenv("` +
		envSQLiteCopy + `")); $b->busyTimeout(30000); if (!$a->backup($b)) { exit(1); }`},
	toolRuby: {"bundle", "exec", toolRuby, "-W0", "-e", `require "sqlite3"; ` +
		`a = SQLite3::Database.new(ENV["` + envSQLiteFile + `"]); b = SQLite3::Database.new(ENV["` + envSQLiteCopy +
		`"]); b.busy_timeout(30000); k = SQLite3::Backup.new(b, "main", a, "main"); k.step(-1); k.finish; b.close`},
	toolNode: {toolNode, "--no-warnings", "-e", `const s = require("node:sqlite"); ` +
		`s.backup(new s.DatabaseSync(process.env.` + envSQLiteFile + `), process.env.` + envSQLiteCopy + `)` +
		`.catch((e) => { console.error(e); process.exit(1); });`},
}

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
	var cmd []string
	switch r.tool {
	case toolSQLite3:
		cmd = []string{"sh", "-c", sqlite3Client}
	case toolPHP:
		cmd = []string{toolPHP, "-r", phpClient}
	case toolRuby:
		cmd = []string{"bundle", "exec", toolRuby, "-W0", "-e", rubyClient}
	case toolNode:
		cmd = []string{toolNode, "--no-warnings", "-e", nodeClient}
	default:
		cmd = []string{toolPython, "-c", pythonClient}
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

// copyTo copies the database in the file from to the file to, both inside the component.
func (r sqliteRunner) copyTo(ctx context.Context, from, to string) error {
	out, err := r.sys.Exec(ctx, r.component, map[string]string{envSQLiteFile: from, envSQLiteCopy: to},
		sqliteCopies[r.tool]...)
	if err != nil {
		return fmt.Errorf("copy %s: %s: %w", from, lastLine(out, nil), err)
	}
	return nil
}

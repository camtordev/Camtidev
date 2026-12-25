package seed

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed/sqldump"
)

// dumpFile is where a script waits in the container of the database, compressed.
const dumpFile = "/tmp/bunji-project.sql.gz"

// Limits of one command line: the length of an argument and how many of them carry the script.
const (
	chunkSize  = 96 << 10
	chunkCount = 8
)

// maxShownErrors is how many failed statements the report quotes.
const maxShownErrors = 5

// buildsTables matches a command that creates the tables itself, so nothing can be there before it.
var buildsTables = regexp.MustCompile(`(?i)\.sql\b|migrat|schema|\bdb[: ](setup|create|prepare|reset|push|sync)|` +
	`syncdb|create[-_ ]?(db|all|tables)`)

func createTables(commands []string) bool {
	return buildsTables.MatchString(strings.Join(commands, "\n"))
}

// sessionTable matches the table that the store of the sessions of an application creates by itself when it starts.
var sessionTable = regexp.MustCompile(`(?i)^(express_?|user_?|http_?)?sessions?$`)

// awaitsTables reports whether nobody has created the tables of the application yet.
func awaitsTables(s Schema) bool {
	return !slices.ContainsFunc(s.Tables, func(t Table) bool { return !sessionTable.MatchString(t.Name) })
}

// loadDump loads the SQL files with which the project creates its database, when the sandbox database has no tables:
// many projects have no migrations and name in their README the file to import (CA-DAT-01.1). Nothing here stops the
// stage: what fails is a warning, and the rest of the file stays loaded.
func (p *Preparer) loadDump(ctx context.Context, in Input, rep *Report) {
	if in.Database == nil || in.SrcDir == "" ||
		in.Database.Engine != sandbox.EngineMySQL && in.Database.Engine != sandbox.EnginePostgres {
		return
	}
	files := sqldump.Find(in.SrcDir, in.Database.Engine)
	if len(files) == 0 {
		return
	}
	if s, err := introspect(ctx, in.System, *in.Database); err != nil || !awaitsTables(s) {
		return
	}
	dump := &DumpReport{}
	rep.Dump = dump
	for _, f := range files {
		p.deps.Logger.InfoContext(ctx, "SQL file of the project", "file", f.Path, "tables", f.Tables())
		failed, err := loadScript(ctx, in.System, *in.Database, f)
		if err != nil {
			p.deps.Logger.WarnContext(ctx, "SQL file not loaded", "file", f.Path, "error", err)
			rep.Warnings = append(rep.Warnings, "SQL file not loaded: "+f.Path+": "+err.Error())
			continue
		}
		dump.Files = append(dump.Files, f.Path)
		dump.Failed += len(failed)
		if len(failed) > 0 {
			shown := failed[:min(len(failed), maxShownErrors)]
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: %d statements failed, the rest was loaded: %s", f.Path,
				len(failed), strings.Join(shown, "; ")))
		}
	}
	p.readSchema(ctx, in, rep)
	if rep.Schema != nil {
		dump.Tables = len(rep.Schema.Tables)
	}
	p.deps.Logger.InfoContext(ctx, "database of the project loaded", "files", dump.Files, "tables", dump.Tables,
		"failed", dump.Failed)
	if dump.Tables > 0 {
		p.refreshWeb(ctx, in, rep)
	}
}

// refreshWeb starts the application again when its home page still fails with the tables in place, because it kept the
// failure of its start.
func (p *Preparer) refreshWeb(ctx context.Context, in Input, rep *Report) {
	if in.Web == nil || !in.Web.Failing(ctx) {
		return
	}
	p.deps.Logger.InfoContext(ctx, "the home page fails after the load, starting the application again")
	if err := in.Web.Restart(ctx); err != nil {
		rep.Warnings = append(rep.Warnings, "the home page fails after loading the database: "+err.Error())
		return
	}
	rep.Dump.Restarted = true
	if in.Web.Failing(ctx) {
		rep.Warnings = append(rep.Warnings, "the home page fails after loading the database and starting again")
	}
}

// loadScript loads f in the sandbox database and returns the errors of the statements that failed.
func loadScript(ctx context.Context, sys System, db Database, f sqldump.File) ([]string, error) {
	if err := sendScript(ctx, sys, db, f.Script(db.Engine)); err != nil {
		return nil, err
	}
	command, env := dumpClient(db, f.Latin())
	script := "gzip -dc " + dumpFile + " | " + command + "; r=$?; rm -f " + dumpFile + "; exit $r"
	if db.Engine == sandbox.EngineMySQL {
		allowTriggers(ctx, sys, db)
	}
	out, err := sys.Exec(ctx, db.Service, env, "sh", "-c", script)
	failed := sqlErrors(out)
	if err != nil && len(failed) == 0 {
		return nil, fmt.Errorf("%s: %w", lastLine(out, nil), err)
	}
	return failed, nil
}

// sendScript writes the script in the container of the database. Commands have no input there, so it travels in their
// arguments, compressed and in several commands when it is long.
func sendScript(ctx context.Context, sys System, db Database, script string) error {
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write([]byte(script)); err != nil {
		return fmt.Errorf("seed: compress: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("seed: compress: %w", err)
	}
	text := base64.StdEncoding.EncodeToString(packed.Bytes())
	redirect := ">"
	for text != "" {
		command := []string{"sh", "-c", `printf %s "$@" | base64 -d ` + redirect + " " + dumpFile, "sh"}
		for i := 0; i < chunkCount && text != ""; i++ {
			// A multiple of 4 keeps each command a whole piece of base64.
			n := min(chunkSize, len(text))
			command, text = append(command, text[:n]), text[n:]
		}
		if out, err := sys.Exec(ctx, db.Service, nil, command...); err != nil {
			return fmt.Errorf("seed: send the file: %s: %w", lastLine(out, nil), err)
		}
		redirect = ">>"
	}
	return nil
}

// dumpClient returns the client that reads the script and goes on after an error. The user of MySQL can only write in
// the sandbox database.
func dumpClient(db Database, latin bool) (string, map[string]string) {
	user, name := shellQuote(db.user()), shellQuote(db.name())
	if db.Engine == sandbox.EnginePostgres {
		env := map[string]string{"PGPASSWORD": db.password(), "PGCLIENTENCODING": "UTF8"}
		if latin {
			env["PGCLIENTENCODING"] = "LATIN1"
		}
		return "psql -X -q -o /dev/null -U " + user + " -d " + name + " -f - 2>&1", env
	}
	charset := "utf8mb4"
	if latin {
		charset = "latin1"
	}
	return "mysql --force --default-character-set=" + charset + " -u" + user + " " + name + " 2>&1 >/dev/null",
		map[string]string{"MYSQL_PWD": db.password()}
}

// allowTriggers lets the user of the sandbox create the triggers and functions of the dump; without it they fail, and
// the rest loads all the same.
func allowTriggers(ctx context.Context, sys System, db Database) {
	_, _ = sys.Exec(ctx, db.Service, nil, "mysql", "-uroot", "-p"+db.password(), "-e",
		"SET GLOBAL log_bin_trust_function_creators = 1")
}

// sqlError matches the line of an error of mysql or psql.
var sqlError = regexp.MustCompile(`(?m)^(?:psql:\S*\s)?(ERROR\b.*)$`)

// sqlErrors returns the errors of the output of the client.
func sqlErrors(out string) []string {
	var failed []string
	for _, m := range sqlError.FindAllStringSubmatch(out, -1) {
		failed = append(failed, strings.TrimSpace(m[1]))
	}
	return failed
}

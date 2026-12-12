package seed

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrMigrationFailed reports a migration that failed; the stage stops (CA-DAT-01.2). The error also carries a
// *MigrationError.
var ErrMigrationFailed = errors.New("seed: migration failed")

// MigrationError is a failed migration run, with the migration that was running.
type MigrationError struct {
	// Migration is the name of the failing migration, or "" when the output does not tell.
	Migration string
	// Command is the migration command.
	Command string
	// Detail is the last line of its output.
	Detail string
}

// Error names the migration and the cause.
func (e *MigrationError) Error() string {
	name := e.Migration
	if name == "" {
		name = "(unknown migration)"
	}
	return fmt.Sprintf("%v: %s: %s", ErrMigrationFailed, name, e.Detail)
}

// Unwrap returns ErrMigrationFailed.
func (e *MigrationError) Unwrap() error { return ErrMigrationFailed }

// laravelMigrationLine matches a line of `php artisan migrate`: the migration name, dots and a status or time.
var laravelMigrationLine = regexp.MustCompile(`^\s*(\d{4}_\d{2}_\d{2}_\d{6}_[A-Za-z0-9_]+)\s+\.*\s*(.*)$`)

// laravelMigration returns the migration that was running when Laravel failed: the last one that did not say DONE.
func laravelMigration(out string) string {
	name := ""
	for _, line := range strings.Split(out, "\n") {
		m := laravelMigrationLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if !strings.Contains(m[2], "DONE") {
			name = m[1]
		}
	}
	return name
}

// migrate runs the migrations of the framework on the sandbox database, if the adapter knows how (CA-DAT-01.1). A
// failure stops the stage with a *MigrationError; there is no question to continue, because without the schema
// there is nothing to fill.
func (p *Preparer) migrate(ctx context.Context, in Input, ad adapter, rep *Report) error {
	p.deps.Logger.InfoContext(ctx, "migrations", "command", ad.migrate)
	out, err := in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c", ad.migrate)
	run := CommandRun{Command: ad.migrate, OK: err == nil}
	if err == nil {
		rep.Commands = append(rep.Commands, run)
		return nil
	}
	run.Error = lastLine(out, err)
	rep.Commands = append(rep.Commands, run)
	name := ""
	if ad.migrationName != nil {
		name = ad.migrationName(out)
	}
	return &MigrationError{Migration: name, Command: ad.migrate, Detail: run.Error}
}

package seed

import (
	"context"
	"errors"
	"fmt"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// ErrSyntheticFailed is returned when the generator could not fill the tables.
var ErrSyntheticFailed = errors.New("seed: synthetic data failed")

// dbRunner runs SQL with the client of the database container.
type dbRunner struct {
	sys System
	db  Database
}

func (r dbRunner) Query(ctx context.Context, sql string) (string, error) {
	var cmd []string
	var env map[string]string
	if r.db.Engine == sandbox.EnginePostgres {
		cmd = []string{"psql", "-U", sandbox.DBUser, "-d", sandbox.DBName, "-At", "-F", "\t", "-c", sql}
		env = map[string]string{"PGPASSWORD": sandbox.DBPassword}
	} else {
		cmd = []string{"mysql", sandbox.MySQLCharset, "-N", "-B", "-u" + sandbox.DBUser, sandbox.DBName, "-e", sql}
		env = mysqlPassword()
	}
	out, err := r.sys.Exec(ctx, r.db.Service, env, cmd...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", lastLine(out, nil), err)
	}
	return out, nil
}

// synthesize fills the empty collections and tables after the seeders of the project ran (seeders, then factories,
// then ours). An application with collections and no database service has no tables to look for.
func (p *Preparer) synthesize(ctx context.Context, in Input, rep *Report) error {
	if in.Synthetic == nil {
		return nil
	}
	collections := p.fillCollections(ctx, in, rep)
	if collections == nil || in.Database != nil {
		if err := p.fillTables(ctx, in, rep); err != nil {
			return err
		}
	}
	if collections == nil {
		return nil
	}
	if rep.Synthetic == nil {
		rep.Synthetic = &synth.Report{}
	}
	rep.Synthetic.Tables = append(rep.Synthetic.Tables, collections.Tables...)
	rep.Synthetic.Warnings = append(rep.Synthetic.Warnings, collections.Warnings...)
	return nil
}

// fillTables fills the empty tables of the database service or of the SQLite file.
// Without a database service, or when the service has no tables because the application does not use it, the database
// is the SQLite file of the web component, when one can be found.
func (p *Preparer) fillTables(ctx context.Context, in Input, rep *Report) error {
	if in.Database != nil {
		if err := p.fill(ctx, in, rep, in.Database.Engine, dbRunner{sys: in.System, db: *in.Database}); err != nil {
			return err
		}
		if len(rep.Synthetic.Tables) > 0 {
			return nil
		}
	}
	target, err := locateSQLite(ctx, in.System)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "synthetic data skipped", "reason", err)
		rep.Warnings = append(rep.Warnings, "synthetic data skipped: "+err.Error())
		return nil
	}
	p.deps.Logger.InfoContext(ctx, "SQLite database for synthetic data", "file", target.runner.file,
		"client", target.runner.tool, "why", target.why)
	rep.SQLite = &SQLiteFile{File: target.runner.file, Client: target.runner.tool, Why: target.why}
	return p.fill(ctx, in, rep, synth.EngineSQLite, target.runner)
}

// fill generates the rows of one database.
func (p *Preparer) fill(ctx context.Context, in Input, rep *Report, engine string, runner synth.Runner) error {
	cfg := synth.Config{Engine: engine, Database: sandbox.DBName, Runner: runner, Seed: in.Synthetic.Seed,
		Lang: in.Synthetic.Lang, Rows: in.Synthetic.Rows, RowsByTable: in.Synthetic.RowsByTable,
		Mapping: in.Synthetic.Mapping, Mapper: in.Synthetic.Mapper, States: statesOf(in.SrcDir)}
	for _, role := range in.Roles {
		if len(role.Users) > 0 {
			cfg.Roles = append(cfg.Roles, role.Name)
		}
	}
	if len(cfg.Roles) > 0 {
		cfg.RoleWords = roleNames(in.SrcDir)
	}
	out, err := synth.Run(ctx, cfg)
	rep.Synthetic = out
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSyntheticFailed, err)
	}
	p.deps.Logger.InfoContext(ctx, "synthetic data generated", "tables", len(out.Tables))
	return nil
}

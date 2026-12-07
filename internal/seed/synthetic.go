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
		cmd = []string{"mysql", "-N", "-B", "-u" + sandbox.DBUser, "-p" + sandbox.DBPassword, sandbox.DBName, "-e", sql}
	}
	out, err := r.sys.Exec(ctx, r.db.Service, env, cmd...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", lastLine(out, nil), err)
	}
	return out, nil
}

// synthesize fills the empty tables after the seeders of the project ran (seeders, then factories, then ours).
func (p *Preparer) synthesize(ctx context.Context, in Input, rep *Report) error {
	if in.Synthetic == nil || in.Database == nil {
		return nil
	}
	cfg := synth.Config{Engine: in.Database.Engine, Database: sandbox.DBName,
		Runner: dbRunner{sys: in.System, db: *in.Database}, Seed: in.Synthetic.Seed, Lang: in.Synthetic.Lang,
		Rows: in.Synthetic.Rows, RowsByTable: in.Synthetic.RowsByTable, Mapping: in.Synthetic.Mapping,
		Mapper: in.Synthetic.Mapper}
	out, err := synth.Run(ctx, cfg)
	rep.Synthetic = out
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSyntheticFailed, err)
	}
	p.deps.Logger.InfoContext(ctx, "synthetic data generated", "tables", len(out.Tables))
	return nil
}

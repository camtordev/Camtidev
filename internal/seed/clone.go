package seed

import (
	"context"
	"fmt"
	"io"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ClonesFile is the record of the clones made, inside the seed directory of the workspace (CA-DAT-05.4).
const ClonesFile = "clones.jsonl"

// execRunner runs the commands of dbclone in the container of the database service.
type execRunner struct {
	sys     System
	service string
}

func (r execRunner) Run(ctx context.Context, command ...string) (string, error) {
	out, err := r.sys.Exec(ctx, r.service, nil, command...)
	if err != nil {
		return out, fmt.Errorf("seed: %s: %w", r.service, err)
	}
	return out, nil
}

// Cloner returns the template and clone maker of the sandbox database. Call MakeTemplate once the data is ready
// (HU-DAT-05); clones is where the duration of each clone is recorded (seed/clones.jsonl), and may be nil.
func (p *Preparer) Cloner(sys System, db Database, clock dbclone.Clock, clones io.Writer) (dbclone.Cloner, error) {
	engine := db.Engine
	if engine != sandbox.EngineMySQL && engine != sandbox.EnginePostgres {
		return nil, fmt.Errorf("seed: no clones for engine %q", engine)
	}
	port := 3306
	if engine == sandbox.EnginePostgres {
		port = 5432
	}
	runner := execRunner{sys: sys, service: db.Service}
	c, err := dbclone.New(dbclone.Config{Engine: engine, Runner: runner, Clock: clock,
		Database: sandbox.DBName, User: sandbox.DBUser, Password: sandbox.DBPassword, Host: db.Service, Port: port,
		Clones: clones})
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	return c, nil
}

// Snapshotter returns the saver of the live sandbox database, so the exploration can undo a destructive action
// (HU-EXP-04): Snapshot once the data is ready, Restore before and after each destructive action.
func Snapshotter(sys System, db Database) (dbclone.Snapshotter, error) {
	engine := db.Engine
	if engine != sandbox.EngineMySQL && engine != sandbox.EnginePostgres {
		return nil, fmt.Errorf("seed: no snapshots for engine %q", engine)
	}
	s, err := dbclone.NewSnapshotter(dbclone.Config{Engine: engine, Runner: execRunner{sys: sys, service: db.Service},
		Database: sandbox.DBName, User: sandbox.DBUser, Password: sandbox.DBPassword, Host: db.Service})
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	return s, nil
}

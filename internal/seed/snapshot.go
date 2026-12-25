package seed

import (
	"context"
	"errors"
	"fmt"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Files of the copies, in the container of each database. They are not taken for data of the application.
const (
	mongoSnapshotFile  = "/tmp/bunji-explore.archive"
	sqliteSnapshotFile = "/tmp/bunji-explore.snapshot"
)

// SnapshotterOf returns the saver of all the data of a system (HU-EXP-04): its SQL database, its MongoDB or, without
// any service, the SQLite file of its web component. It fails when there is no data that it can save.
func SnapshotterOf(ctx context.Context, sys System, rc recipe.Recipe) (dbclone.Snapshotter, error) {
	var all snapshots
	if db, _ := runningDatabase(ctx, sys, rc); db != nil {
		s, err := Snapshotter(sys, *db)
		if err != nil {
			return nil, err
		}
		all = append(all, s)
	}
	for _, svc := range rc.Services {
		if svc.Engine == sandbox.EngineMongo {
			all = append(all, mongoSnapshot{sys: sys, service: svc.Name})
		}
	}
	if len(all) > 0 {
		return all, nil
	}
	file, err := locateSQLite(ctx, sys)
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	return sqliteSnapshot{file.runner}, nil
}

// snapshots saves and restores several databases together.
type snapshots []dbclone.Snapshotter

func (all snapshots) Snapshot(ctx context.Context) error {
	var errs []error
	for _, s := range all {
		errs = append(errs, s.Snapshot(ctx))
	}
	return errors.Join(errs...)
}

func (all snapshots) Restore(ctx context.Context) error {
	var errs []error
	for _, s := range all {
		errs = append(errs, s.Restore(ctx))
	}
	return errors.Join(errs...)
}

// dropMongo removes every database of the application, so what the exploration created goes too.
const dropMongo = `db.adminCommand({listDatabases: 1}).databases.forEach((d) => { ` +
	`if (!["admin", "config", "local"].includes(d.name)) db.getSiblingDB(d.name).dropDatabase(); })`

type mongoSnapshot struct {
	sys     System
	service string
}

func (m mongoSnapshot) Snapshot(ctx context.Context) error {
	out, err := m.sys.Exec(ctx, m.service, nil, "mongodump", "--quiet", "--archive="+mongoSnapshotFile)
	if err != nil {
		return fmt.Errorf("seed: mongodb snapshot: %s: %w", lastLine(out, nil), err)
	}
	return nil
}

func (m mongoSnapshot) Restore(ctx context.Context) error {
	if out, err := m.sys.Exec(ctx, m.service, nil, "mongosh", "--quiet", "--eval", dropMongo); err != nil {
		return fmt.Errorf("seed: mongodb restore: %s: %w", lastLine(out, nil), err)
	}
	out, err := m.sys.Exec(ctx, m.service, nil, "mongorestore", "--quiet", "--archive="+mongoSnapshotFile,
		"--nsExclude=admin.*", "--nsExclude=config.*")
	if err != nil {
		return fmt.Errorf("seed: mongodb restore: %s: %w", lastLine(out, nil), err)
	}
	return nil
}

type sqliteSnapshot struct{ file sqliteRunner }

func (s sqliteSnapshot) Snapshot(ctx context.Context) error {
	if err := s.file.copyTo(ctx, s.file.file, sqliteSnapshotFile); err != nil {
		return fmt.Errorf("seed: sqlite snapshot: %w", err)
	}
	return nil
}

func (s sqliteSnapshot) Restore(ctx context.Context) error {
	if err := s.file.copyTo(ctx, sqliteSnapshotFile, s.file.file); err != nil {
		return fmt.Errorf("seed: sqlite restore: %w", err)
	}
	return nil
}

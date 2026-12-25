package dbclone

import (
	"context"
	"fmt"
	"path"
)

// Snapshotter saves the content of the live database and puts it back, so a destructive action
// can be undone during the exploration (HU-EXP-04). The database keeps its name and its
// connections; only its content changes.
type Snapshotter interface {
	// Snapshot saves the current content of the database inside its container.
	Snapshot(ctx context.Context) error
	// Restore puts back the content of the last snapshot.
	Restore(ctx context.Context) error
}

// NewSnapshotter returns the Snapshotter of the engine: pg_dump and pg_restore for PostgreSQL,
// mysqldump and mysql for MySQL and MariaDB.
func NewSnapshotter(cfg Config) (Snapshotter, error) {
	if err := needRunner(cfg); err != nil {
		return nil, err
	}
	dir := cfg.Dir
	if dir == "" {
		dir = "/tmp"
	}
	switch cfg.Engine {
	case EnginePostgres:
		return &pgSnapshot{cfg: cfg, file: path.Join(dir, "bunji-explore.dump")}, nil
	case EngineMySQL:
		return &mysqlSnapshot{cfg: cfg, file: path.Join(dir, "bunji-explore.sql")}, nil
	default:
		return nil, fmt.Errorf("dbclone: no snapshots for engine %q", cfg.Engine)
	}
}

type pgSnapshot struct {
	cfg  Config
	file string
}

func (p *pgSnapshot) Snapshot(ctx context.Context) error {
	if _, err := p.cfg.Runner.Run(ctx, "pg_dump", "-U", p.cfg.User, "-d", p.cfg.Database, "-Fc", "-f",
		p.file); err != nil {
		return fmt.Errorf("dbclone: postgres snapshot: %w", err)
	}
	return nil
}

// Restore drops every object of the snapshot and creates it again with its rows, in one
// transaction; the sequences go back to their saved values.
func (p *pgSnapshot) Restore(ctx context.Context) error {
	err := releasing(ctx, patience, func() error {
		_, err := p.cfg.Runner.Run(ctx, "pg_restore", "-U", p.cfg.User, "-d", p.cfg.Database, "--clean",
			"--if-exists", "--single-transaction", "--no-owner", p.file)
		return err
	}, p.release)
	if err != nil {
		return fmt.Errorf("dbclone: postgres restore: %w", err)
	}
	return nil
}

type mysqlSnapshot struct {
	cfg  Config
	file string
}

func (m *mysqlSnapshot) Snapshot(ctx context.Context) error {
	dump := m.cfg.DumpCommand
	if dump == "" {
		dump = "mysqldump"
	}
	script := fmt.Sprintf("%s --single-transaction --routines --triggers --add-drop-table -uroot -p%s %s > %s",
		dump, m.cfg.Password, m.cfg.Database, m.file)
	if _, err := m.cfg.Runner.Run(ctx, "sh", "-c", script); err != nil {
		return fmt.Errorf("dbclone: mysql snapshot: %w", err)
	}
	return nil
}

// Restore loads the dump, which drops and creates each table again with its rows.
func (m *mysqlSnapshot) Restore(ctx context.Context) error {
	script := fmt.Sprintf("mysql -uroot -p%s %s < %s", m.cfg.Password, m.cfg.Database, m.file)
	err := releasing(ctx, patience, func() error {
		_, err := m.cfg.Runner.Run(ctx, "sh", "-c", script)
		return err
	}, m.release)
	if err != nil {
		return fmt.Errorf("dbclone: mysql restore: %w", err)
	}
	return nil
}

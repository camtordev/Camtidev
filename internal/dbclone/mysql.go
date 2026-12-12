package dbclone

import (
	"context"
	"fmt"
	"path"
)

type mysql struct {
	cfg Config
	rec *recorder
}

func (m *mysql) dumpFile() string {
	dir := m.cfg.Dir
	if dir == "" {
		dir = "/tmp"
	}
	return path.Join(dir, "bunji-template.sql")
}

func (m *mysql) sql(ctx context.Context, sql string) error {
	if _, err := m.cfg.Runner.Run(ctx, "mysql", "-uroot", "-p"+m.cfg.Password, "-e", sql); err != nil {
		return fmt.Errorf("dbclone: mysql: %w", err)
	}
	return nil
}

// MakeTemplate dumps the database once and leaves the application user with read access only to it.
func (m *mysql) MakeTemplate(ctx context.Context) error {
	dump := m.cfg.DumpCommand
	if dump == "" {
		dump = "mysqldump"
	}
	script := fmt.Sprintf("%s --single-transaction --routines --triggers -uroot -p%s %s > %s",
		dump, m.cfg.Password, m.cfg.Database, m.dumpFile())
	if _, err := m.cfg.Runner.Run(ctx, "sh", "-c", script); err != nil {
		return fmt.Errorf("dbclone: mysql dump: %w", err)
	}
	return m.sql(ctx, fmt.Sprintf("REVOKE ALL PRIVILEGES ON `%s`.* FROM '%s'@'%%'; "+
		"GRANT SELECT ON `%s`.* TO '%s'@'%%'; FLUSH PRIVILEGES;",
		m.cfg.Database, m.cfg.User, m.cfg.Database, m.cfg.User))
}

func (m *mysql) Clone(ctx context.Context, name string) (Target, error) {
	if err := checkName(name); err != nil {
		return Target{}, err
	}
	start := m.cfg.Clock.Now()
	if err := m.sql(ctx, fmt.Sprintf("CREATE DATABASE `%s`; GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'%%'; "+
		"FLUSH PRIVILEGES;", name, name, m.cfg.User)); err != nil {
		return Target{}, err
	}
	restore := fmt.Sprintf("mysql -uroot -p%s %s < %s", m.cfg.Password, name, m.dumpFile())
	if _, err := m.cfg.Runner.Run(ctx, "sh", "-c", restore); err != nil {
		return Target{}, fmt.Errorf("dbclone: mysql restore: %w", err)
	}
	d := m.cfg.Clock.Now().Sub(start)
	m.rec.add(name, MethodDumpRestore, d)
	return Target{Database: name, Method: MethodDumpRestore, Duration: d, DSN: fmt.Sprintf(
		"mysql://%s:%s@%s:%d/%s", m.cfg.User, m.cfg.Password, m.cfg.Host, m.cfg.Port, name)}, nil
}

func (m *mysql) Drop(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return m.sql(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", name))
}

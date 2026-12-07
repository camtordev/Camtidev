package dbclone

import (
	"context"
	"fmt"
)

type postgres struct {
	cfg Config
	rec *recorder
}

func (p *postgres) psql(ctx context.Context, sql string) error {
	// The maintenance database is used so the template itself never has a connection.
	if _, err := p.cfg.Runner.Run(ctx, "psql", "-U", p.cfg.User, "-d", "postgres", "-v", "ON_ERROR_STOP=1",
		"-c", sql); err != nil {
		return fmt.Errorf("dbclone: postgres: %w", err)
	}
	return nil
}

func (p *postgres) MakeTemplate(ctx context.Context) error {
	return p.psql(ctx, fmt.Sprintf(`ALTER DATABASE "%s" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false`, p.cfg.Database))
}

func (p *postgres) Clone(ctx context.Context, name string) (Target, error) {
	if err := checkName(name); err != nil {
		return Target{}, err
	}
	start := p.cfg.Clock.Now()
	if err := p.psql(ctx, fmt.Sprintf(`CREATE DATABASE "%s" TEMPLATE "%s"`, name, p.cfg.Database)); err != nil {
		return Target{}, err
	}
	d := p.cfg.Clock.Now().Sub(start)
	p.rec.add(name, MethodTemplateDatabase, d)
	return Target{Database: name, Method: MethodTemplateDatabase, Duration: d, DSN: fmt.Sprintf(
		"postgresql://%s:%s@%s:%d/%s", p.cfg.User, p.cfg.Password, p.cfg.Host, p.cfg.Port, name)}, nil
}

func (p *postgres) Drop(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return p.psql(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, name))
}

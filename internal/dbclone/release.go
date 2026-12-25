package dbclone

import (
	"context"
	"fmt"
	"time"
)

// An application may answer a page and leave its transaction open, as one in Python that never closes its connection.
// The tables that it read cannot be replaced until it ends, and a restoration waited for ever (cbt-flask). What holds
// it back is closed, and only then: an application opens another connection when it finds one closed.

// patience is how long a restoration may take before looking at what holds it back, and between one look and the next.
const patience = 3 * time.Second

// releasing runs work and, while it goes on, calls release at every interval.
func releasing(ctx context.Context, every time.Duration, work func() error, release func(context.Context)) error {
	done := make(chan error, 1)
	go func() { done <- work() }()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			release(ctx)
		}
	}
}

// releasePostgres closes the connections that stopped in the middle of a transaction and hold somebody back.
const releasePostgres = "SELECT pg_terminate_backend(b.pid) FROM pg_stat_activity w " +
	"CROSS JOIN LATERAL unnest(pg_blocking_pids(w.pid)) AS x(pid) JOIN pg_stat_activity b ON b.pid = x.pid " +
	"WHERE w.datname = current_database() AND b.state LIKE 'idle in transaction%'"

// releaseMySQL is a script that, when somebody waits for a table, closes the connections that do nothing and hold one
// of them. A server that does not say who does, as MariaDB, has all the ones that do nothing closed.
const releaseMySQL = `export MYSQL_PWD='%[1]s'; q() { mysql -uroot -N -B -e "$1" 2>/dev/null; }; ` +
	`w=$(q "SELECT COUNT(*) FROM information_schema.processlist WHERE state LIKE 'Waiting for%%lock'"); ` +
	`[ "${w:-0}" -gt 0 ] || exit 0; ` +
	`ids=$(q "SELECT DISTINCT t.processlist_id FROM performance_schema.metadata_locks l ` +
	`JOIN performance_schema.threads t ON t.thread_id = l.owner_thread_id WHERE l.lock_status = 'GRANTED' ` +
	`AND l.object_schema = '%[2]s' AND t.processlist_command = 'Sleep'"); ` +
	`[ -n "$ids" ] || ids=$(q "SELECT id FROM information_schema.processlist ` +
	`WHERE command = 'Sleep' AND db = '%[2]s'"); ` +
	`for i in $ids; do q "KILL $i"; done`

// release closes what holds a restoration of PostgreSQL back. When it cannot, the restoration goes on waiting.
func (p *pgSnapshot) release(ctx context.Context) {
	_, _ = p.cfg.Runner.Run(ctx, "psql", "-U", p.cfg.User, "-d", p.cfg.Database, "-c", releasePostgres)
}

// release closes what holds a restoration of MySQL back.
func (m *mysqlSnapshot) release(ctx context.Context) {
	_, _ = m.cfg.Runner.Run(ctx, "sh", "-c", fmt.Sprintf(releaseMySQL, m.cfg.Password, m.cfg.Database))
}

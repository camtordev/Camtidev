package replica

import (
	"context"
	"database/sql"
	"time"
)

// appSessionsSchema keeps the sessions of the application next to the access sessions of the same
// ID: their state, resources, role and preparation time (CA-REP-01.3).
const appSessionsSchema = `
CREATE TABLE IF NOT EXISTS app_sessions (
  id TEXT PRIMARY KEY, key TEXT NOT NULL, role TEXT NOT NULL, state TEXT NOT NULL,
  prepare_ms INTEGER NOT NULL DEFAULT -1, error TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL);`

// saveSession records the state of a session; a failure is logged by nobody, since the state in
// memory is the one that serves.
func (a *Access) saveSession(ctx context.Context, s AppSession, now time.Time) {
	_, _ = a.db.ExecContext(ctx, `INSERT INTO app_sessions (id, key, role, state, prepare_ms, error, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET key = excluded.key, role = excluded.role,
		state = excluded.state, prepare_ms = CASE WHEN excluded.prepare_ms >= 0 THEN excluded.prepare_ms
		ELSE app_sessions.prepare_ms END, error = excluded.error, updated_at = excluded.updated_at`,
		s.ID, s.Key, s.Role, string(s.State), prepareMillis(s), s.Err, stamp(now))
}

// prepareMillis is the preparation time to record: only a ready session has one, and -1 keeps the last.
func prepareMillis(s AppSession) int64 {
	if s.State != StateReady {
		return -1
	}
	return s.Prepare.Milliseconds()
}

// wasExpired reports whether the last session of id was closed for inactivity.
func (a *Access) wasExpired(ctx context.Context, id string) bool {
	var state string
	err := a.db.QueryRowContext(ctx, `SELECT state FROM app_sessions WHERE id = ?`, id).Scan(&state)
	return err == nil && state == string(StateExpired)
}

// openAppSessions returns the key of each session that still holds resources, by session ID.
func (a *Access) openAppSessions(ctx context.Context) (map[string]string, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, key FROM app_sessions WHERE state IN (?, ?, ?)`,
		string(StatePreparing), string(StateReady), string(StateFailed))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		out[id] = key
	}
	return out, rows.Err()
}

// closedAccessSessions returns the access sessions closed by a revocation (CA-REP-10.2).
func (a *Access) closedAccessSessions(ctx context.Context) map[string]bool {
	rows, err := a.db.QueryContext(ctx, `SELECT s.id FROM sessions s JOIN app_sessions a ON a.id = s.id
		WHERE s.closed_at IS NOT NULL AND a.state NOT IN (?, ?)`, string(StateClosed), string(StateExpired))
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

// PrepareTimes returns the preparation time of every session that got ready, in milliseconds
// (CA-REP-01.3).
func (a *Access) PrepareTimes(ctx context.Context) (map[string]int64, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, prepare_ms FROM app_sessions WHERE prepare_ms >= 0`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var ms sql.NullInt64
		if err := rows.Scan(&id, &ms); err != nil {
			return nil, err
		}
		out[id] = ms.Int64
	}
	return out, rows.Err()
}

package telemetry

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // Registers the pure Go "sqlite" driver (no cgo, ADR-022).
)

// usageSchema is the usage table of the replica server (HU-OBS-01).
const usageSchema = `CREATE TABLE IF NOT EXISTS llm_usage (
  id INTEGER PRIMARY KEY AUTOINCREMENT, time TEXT NOT NULL, stage TEXT NOT NULL, session TEXT NOT NULL,
  provider TEXT NOT NULL, model TEXT NOT NULL, input_tokens INTEGER NOT NULL, output_tokens INTEGER NOT NULL,
  cost_usd REAL NOT NULL);`

// SQLiteStore is the UsageStore of the replica server: one row per LLM call in a SQLite file. It is
// safe for concurrent use.
type SQLiteStore struct {
	db *sql.DB
}

var _ UsageStore = (*SQLiteStore)(nil)

// OpenSQLiteStore opens or creates the usage table in the SQLite file at path.
func OpenSQLiteStore(ctx context.Context, path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open usage store: %w: %w", ErrStore, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, usageSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open usage store: %w: %w", ErrStore, err)
	}
	return &SQLiteStore{db: db}, nil
}

// Close closes the database.
func (s *SQLiteStore) Close() error { return s.db.Close() }

// Append stores one record.
func (s *SQLiteStore) Append(ctx context.Context, rec UsageRecord) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO llm_usage
	  (time, stage, session, provider, model, input_tokens, output_tokens, cost_usd) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.Time.UTC().Format(time.RFC3339Nano), rec.Stage, rec.Session, rec.Provider, rec.Model,
		rec.InputTokens, rec.OutputTokens, rec.CostUSD)
	if err != nil {
		return fmt.Errorf("append usage: %w: %w", ErrStore, err)
	}
	return nil
}

// Load returns every stored record in insertion order.
func (s *SQLiteStore) Load(ctx context.Context) ([]UsageRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT time, stage, session, provider, model, input_tokens,
	  output_tokens, cost_usd FROM llm_usage ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("load usage: %w: %w", ErrStore, err)
	}
	defer func() { _ = rows.Close() }()
	var out []UsageRecord
	for rows.Next() {
		var rec UsageRecord
		var at string
		if err := rows.Scan(&at, &rec.Stage, &rec.Session, &rec.Provider, &rec.Model, &rec.InputTokens,
			&rec.OutputTokens, &rec.CostUSD); err != nil {
			return nil, fmt.Errorf("load usage: %w: %w", ErrStore, err)
		}
		if rec.Time, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("load usage: %w: %w", ErrMalformedRecord, err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load usage: %w: %w", ErrStore, err)
	}
	return out, nil
}

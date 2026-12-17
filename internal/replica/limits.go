package replica

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// limitsSchema counts the questions to the agent per session and per UTC day (HU-AGE-07).
const limitsSchema = `
CREATE TABLE IF NOT EXISTS agent_usage (session_id TEXT PRIMARY KEY, count INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS agent_daily (day TEXT PRIMARY KEY, count INTEGER NOT NULL);`

// Limit is the limit a question reached; empty when it may go on.
type Limit string

// Limits of the agent.
const (
	LimitNone    Limit = ""
	LimitSession Limit = "session"
	LimitDay     Limit = "day"
)

// alertShare is the share of the daily limit at which the replica logs a warning (HU-OBS-03).
const alertShare = 0.8

// TakeQuestion counts one question of session when neither limit is reached and returns the limit
// reached otherwise, without counting it (CA-AGE-07.1). The day is the UTC day of the clock, so the
// daily count starts over at midnight (CA-AGE-07.2). A limit of 0 means no limit. used is the count
// of the day after this question.
func (a *Access) TakeQuestion(ctx context.Context, session string, cfg AgentCfg) (reached Limit, used int,
	err error) {
	day := a.clock.Now().UTC().Format("2006-01-02")
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return LimitNone, 0, fmt.Errorf("replica: count question: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	perSession, err := count(ctx, tx, "SELECT count FROM agent_usage WHERE session_id = ?", session)
	if err != nil {
		return LimitNone, 0, err
	}
	perDay, err := count(ctx, tx, "SELECT count FROM agent_daily WHERE day = ?", day)
	if err != nil {
		return LimitNone, 0, err
	}
	switch {
	case cfg.QuestionsPerSession > 0 && perSession >= cfg.QuestionsPerSession:
		return LimitSession, perDay, nil
	case cfg.QuestionsPerDay > 0 && perDay >= cfg.QuestionsPerDay:
		return LimitDay, perDay, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_usage (session_id, count) VALUES (?, 1)
	  ON CONFLICT(session_id) DO UPDATE SET count = count + 1`, session); err != nil {
		return LimitNone, 0, fmt.Errorf("replica: count question: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_daily (day, count) VALUES (?, 1)
	  ON CONFLICT(day) DO UPDATE SET count = count + 1`, day); err != nil {
		return LimitNone, 0, fmt.Errorf("replica: count question: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return LimitNone, 0, fmt.Errorf("replica: count question: %w", err)
	}
	return LimitNone, perDay + 1, nil
}

func count(ctx context.Context, tx *sql.Tx, query, arg string) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, query, arg).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("replica: read question count: %w", err)
	}
	return n, nil
}

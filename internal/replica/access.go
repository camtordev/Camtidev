package replica

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // Registers the pure Go "sqlite" driver (no cgo, ADR-022).
)

// Access errors.
var (
	// ErrInvalidToken reports a missing or unknown token (CA-REP-10.1).
	ErrInvalidToken = errors.New("replica: invalid token")
	// ErrRevoked reports a revoked token (CA-REP-10.2).
	ErrRevoked = errors.New("replica: token revoked")
	// ErrNoSession reports a cookie whose session does not exist or is closed.
	ErrNoSession = errors.New("replica: no session")
)

// Clock tells the time; tests inject a controllable one.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
}

// SystemClock is the real Clock.
type SystemClock struct{}

// Now implements Clock.
func (SystemClock) Now() time.Time { return time.Now() }

// Token is an access token. Only the SHA-256 of its secret is stored.
type Token struct {
	ID        string
	Name      string
	CreatedAt time.Time
	// RevokedAt is the zero time while the token is valid.
	RevokedAt time.Time
}

// Session is the session a token was exchanged for.
type Session struct {
	ID    string
	Token string
}

// Access keeps tokens, revocations and sessions in SQLite (HU-REP-10).
type Access struct {
	db    *sql.DB
	clock Clock
}

const accessSchema = `
CREATE TABLE IF NOT EXISTS tokens (
  id TEXT PRIMARY KEY, hash TEXT NOT NULL UNIQUE, name TEXT NOT NULL,
  created_at TEXT NOT NULL, revoked_at TEXT);
CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY, token_id TEXT NOT NULL REFERENCES tokens(id),
  created_at TEXT NOT NULL, closed_at TEXT);
CREATE TABLE IF NOT EXISTS settings (name TEXT PRIMARY KEY, value BLOB NOT NULL);` + appSessionsSchema + limitsSchema

// OpenAccess opens or creates the state database at path.
func OpenAccess(ctx context.Context, path string, clock Clock) (*Access, error) {
	if clock == nil {
		clock = SystemClock{}
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("replica: open state: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, accessSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("replica: create state: %w", err)
	}
	return &Access{db: db, clock: clock}, nil
}

// Close closes the database.
func (a *Access) Close() error { return a.db.Close() }

// CreateToken stores a new token and returns it with its secret, which is shown only once.
func (a *Access) CreateToken(ctx context.Context, name string) (Token, string, error) {
	secret, err := randomString(32)
	if err != nil {
		return Token{}, "", err
	}
	id, err := randomString(6)
	if err != nil {
		return Token{}, "", err
	}
	tok := Token{ID: "tok_" + id, Name: name, CreatedAt: a.clock.Now().UTC()}
	_, err = a.db.ExecContext(ctx, `INSERT INTO tokens (id, hash, name, created_at) VALUES (?, ?, ?, ?)`,
		tok.ID, hashSecret(secret), name, stamp(tok.CreatedAt))
	if err != nil {
		return Token{}, "", fmt.Errorf("replica: create token: %w", err)
	}
	return tok, secret, nil
}

// RevokeToken revokes a token and closes its open sessions, returning how many were closed.
func (a *Access) RevokeToken(ctx context.Context, id string) (int, error) {
	res, err := a.db.ExecContext(ctx, `UPDATE tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		stamp(a.clock.Now()), id)
	if err != nil {
		return 0, fmt.Errorf("replica: revoke token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var exists int
		if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokens WHERE id = ?`, id).Scan(&exists); err != nil {
			return 0, fmt.Errorf("replica: revoke token: %w", err)
		}
		if exists == 0 {
			return 0, fmt.Errorf("%w: %s", ErrInvalidToken, id)
		}
	}
	return a.closeSessions(ctx, id)
}

// Tokens lists every token, oldest first.
func (a *Access) Tokens(ctx context.Context) ([]Token, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, created_at, revoked_at FROM tokens ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("replica: list tokens: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Token
	for rows.Next() {
		var t Token
		var created string
		var revoked sql.NullString
		if err := rows.Scan(&t.ID, &t.Name, &created, &revoked); err != nil {
			return nil, fmt.Errorf("replica: list tokens: %w", err)
		}
		t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if revoked.Valid {
			t.RevokedAt, _ = time.Parse(time.RFC3339Nano, revoked.String)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Exchange checks the secret of a link and opens a session for its token. A missing, unknown or
// revoked token opens no session (CA-REP-10.1, CA-REP-10.2).
func (a *Access) Exchange(ctx context.Context, secret string) (Session, error) {
	if secret == "" {
		return Session{}, ErrInvalidToken
	}
	var id string
	var revoked sql.NullString
	err := a.db.QueryRowContext(ctx, `SELECT id, revoked_at FROM tokens WHERE hash = ?`, hashSecret(secret)).
		Scan(&id, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrInvalidToken
	}
	if err != nil {
		return Session{}, fmt.Errorf("replica: exchange: %w", err)
	}
	if revoked.Valid {
		return Session{}, fmt.Errorf("%w: %s", ErrRevoked, id)
	}
	sid, err := randomString(24)
	if err != nil {
		return Session{}, err
	}
	_, err = a.db.ExecContext(ctx, `INSERT INTO sessions (id, token_id, created_at) VALUES (?, ?, ?)`,
		sid, id, stamp(a.clock.Now()))
	if err != nil {
		return Session{}, fmt.Errorf("replica: open session: %w", err)
	}
	return Session{ID: sid, Token: id}, nil
}

// Check returns the open session with that ID. When its token was revoked it closes every session
// of the token and fails with ErrRevoked (CA-REP-10.2).
func (a *Access) Check(ctx context.Context, sessionID string) (Session, error) {
	var s Session
	var revoked, closed sql.NullString
	err := a.db.QueryRowContext(ctx, `SELECT s.id, s.token_id, t.revoked_at, s.closed_at FROM sessions s
		JOIN tokens t ON t.id = s.token_id WHERE s.id = ?`, sessionID).Scan(&s.ID, &s.Token, &revoked, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("replica: check session: %w", err)
	}
	if revoked.Valid {
		if _, err := a.closeSessions(ctx, s.Token); err != nil {
			return Session{}, err
		}
		return Session{}, fmt.Errorf("%w: %s", ErrRevoked, s.Token)
	}
	if closed.Valid {
		return Session{}, ErrNoSession
	}
	return s, nil
}

// OpenSessions counts the open sessions, of one token or of all when token is empty.
func (a *Access) OpenSessions(ctx context.Context, token string) (int, error) {
	var n int
	err := a.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sessions WHERE closed_at IS NULL AND (? = '' OR token_id = ?)`, token, token).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("replica: count sessions: %w", err)
	}
	return n, nil
}

// CookieKey returns the key that signs the session cookies, creating it on first use.
func (a *Access) CookieKey(ctx context.Context) ([]byte, error) {
	var key []byte
	err := a.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE name = 'cookie_key'`).Scan(&key)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("replica: cookie key: %w", err)
	}
	key = make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("replica: cookie key: %w", err)
	}
	const insert = `INSERT OR IGNORE INTO settings (name, value) VALUES ('cookie_key', ?)`
	if _, err := a.db.ExecContext(ctx, insert, key); err != nil {
		return nil, fmt.Errorf("replica: cookie key: %w", err)
	}
	return a.CookieKey(ctx)
}

func (a *Access) closeSessions(ctx context.Context, token string) (int, error) {
	res, err := a.db.ExecContext(ctx, `UPDATE sessions SET closed_at = ? WHERE token_id = ? AND closed_at IS NULL`,
		stamp(a.clock.Now()), token)
	if err != nil {
		return 0, fmt.Errorf("replica: close sessions: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("replica: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

package synth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.2: a check lists numbers without quotes. SQLAlchemy puts CHECK (x IN (0, 1)) on every Boolean column, and
// the rows of bluelog and albumy were rejected.
func TestDAT03_2_CheckWithNumbers(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE post (id INTEGER NOT NULL, title VARCHAR(60) NOT NULL,
  can_comment BOOLEAN NOT NULL, level INTEGER NOT NULL, state VARCHAR(10) NOT NULL, PRIMARY KEY (id),
  CHECK (can_comment IN (0, 1)), CHECK (level IN (-1, 5, 10)), CHECK (state IN ('v1', 'v2')));`, "")
	ctx := context.Background()

	_, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 20})

	require.NoError(t, err)
	out, err := db.Query(ctx, "SELECT count(*) FROM post")
	require.NoError(t, err)
	assert.Equal(t, "20", strings.TrimSpace(out))
}

// CA-DAT-03.2: with one user and a table that takes at most a row for each, the other rows have no user (cbt-flask had
// a single teacher).
func TestDAT03_2_MoreRowsThanUsers(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE users (id INTEGER PRIMARY KEY, name VARCHAR(20) NOT NULL);
INSERT INTO users VALUES (1, 'admin');
CREATE TABLE teachers (id INTEGER PRIMARY KEY, name VARCHAR(20) NOT NULL,
  user_id INTEGER UNIQUE REFERENCES users(id));`,
		"")
	ctx := context.Background()

	_, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 20})

	require.NoError(t, err)
	out, err := db.Query(ctx, "SELECT count(*) FROM teachers")
	require.NoError(t, err)
	assert.Equal(t, "20", strings.TrimSpace(out))
}

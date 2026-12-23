package synth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.2: the number of datetime(6) is a precision, not a length. Before, Rails got "2025-0" as created_at,
// read it as nil and its pages with a date failed with HTTP 500.
func TestDAT03_2_SQLitePrecisionIsNotALength(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE posts (id integer PRIMARY KEY AUTOINCREMENT, title varchar(8) NOT NULL,
  created_at datetime(6) NOT NULL, price decimal(8,2) NOT NULL);`, "")
	ctx := context.Background()

	_, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 5})

	require.NoError(t, err)
	bad, err := db.Query(ctx, "SELECT count(*) FROM posts WHERE length(created_at) <> 19 OR length(title) > 8")
	require.NoError(t, err)
	assert.Equal(t, "0", strings.TrimSpace(bad))
}

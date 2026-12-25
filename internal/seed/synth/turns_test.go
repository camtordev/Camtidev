package synth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.2: the parents take turns, so each one has a row before any has two: many pages expect one for each user
// and only the code says it (Unify Store). A table of pairs still gets different ones.
func TestDAT03_2_ParentsTakeTurns(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE person (id integer PRIMARY KEY, nick varchar(20) NOT NULL);
CREATE TABLE wishlist (id integer PRIMARY KEY, person_id integer NOT NULL REFERENCES person (id));
CREATE TABLE item (id integer PRIMARY KEY, title varchar(20) NOT NULL);
CREATE TABLE wished (list_id integer NOT NULL REFERENCES wishlist (id), item_id integer NOT NULL REFERENCES item (id),
  PRIMARY KEY (list_id, item_id));`, "")
	ctx := context.Background()

	rep, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 12})

	require.NoError(t, err)
	assert.Empty(t, rep.Warnings)
	out, err := db.Query(ctx, "SELECT (SELECT count(DISTINCT person_id) FROM wishlist), (SELECT count(*) FROM wished)")
	require.NoError(t, err)
	assert.Equal(t, "12\t12", strings.TrimSpace(out))
}

package synth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1: the values made distinct on purpose keep the length of their column (a key of two letters stopped the
// run of Gestao-Escolar), and a table that the database refuses for a rule nobody can read is left empty with a
// warning: the others get their rows.
func TestDAT03_1_ShortKeysAndRefusedTables(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE area (code varchar(2) NOT NULL PRIMARY KEY CHECK (length(code) <= 2),
  name varchar(30) NOT NULL);
CREATE TABLE odd (id integer PRIMARY KEY, zone varchar(9) NOT NULL);
CREATE TRIGGER no_odd BEFORE INSERT ON odd BEGIN SELECT RAISE(ABORT, 'zone is not valid'); END;
CREATE TABLE odd_child (id integer PRIMARY KEY, odd_id integer REFERENCES odd (id));
CREATE TABLE topic (id integer PRIMARY KEY, area_code varchar(2) NOT NULL REFERENCES area (code));`, "")
	ctx := context.Background()

	rep, err := synth.Run(ctx, synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 2, Rows: 60})

	require.NoError(t, err)
	out, err := db.Query(ctx, "SELECT (SELECT count(*) FROM area), (SELECT max(length(code)) FROM area), "+
		"(SELECT count(*) FROM topic), (SELECT count(*) FROM odd), (SELECT count(*) FROM odd_child)")
	require.NoError(t, err)
	assert.Equal(t, "60\t2\t60\t0\t60", strings.TrimSpace(out))
	require.Len(t, rep.Warnings, 1)
	assert.Contains(t, rep.Warnings[0], "insert into odd")
	assert.Contains(t, rep.Tables, synth.TableReport{Name: "odd", Skipped: true, Reason: synth.ReasonRefused})
}

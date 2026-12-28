package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-04.1: what may give a user another role is read from the database: the marks that are off, the kinds that the
// columns of its rows have and the small tables that they point to. Its own data and a table with many values are not.
func TestDAT04_1_ChangesThatMayGiveARole(t *testing.T) {
	const schema = `CREATE TABLE ranks (id integer PRIMARY KEY, title text NOT NULL);
CREATE TABLE people (id integer PRIMARY KEY, mail text NOT NULL UNIQUE, bio text, boss boolean NOT NULL,
  rank integer NOT NULL REFERENCES ranks(id), kind text NOT NULL);`
	db := openLiteWith(t, schema, "?_pragma=foreign_keys(1)")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	for _, sql := range []string{"INSERT INTO ranks VALUES (1,'plain'),(2,'chief')",
		"INSERT INTO people VALUES (1,'a@b.c','one',0,1,'guest'),(2,'d@e.f','two',0,2,'admin')"} {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}

	got, err := synth.RoleChanges(ctx, cfg, "a@b.c", synth.User{Login: "a@b.c", Role: "admin"})

	require.NoError(t, err)
	assert.Equal(t, synth.RoleChange{Table: "people", Key: "1", Column: "kind", Value: "admin", Old: "guest"}, got[0])
	assert.Contains(t, got, synth.RoleChange{Table: "people", Key: "1", Column: "boss", Value: "1", Old: "0",
		Flag: true})
	assert.Contains(t, got, synth.RoleChange{Table: "people", Key: "1", Column: "rank", Value: "2", Old: "1"})

	require.NoError(t, synth.ChangeRole(ctx, cfg, got[0], false))
	assert.Equal(t, []string{"admin"}, column(t, db, "SELECT kind FROM people WHERE id=1"))
	require.NoError(t, synth.ChangeRole(ctx, cfg, got[0], true))
	assert.Equal(t, []string{"guest"}, column(t, db, "SELECT kind FROM people WHERE id=1"))
}

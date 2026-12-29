package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-04.1: a user that enters is copied with everything that is only its own, whatever its tables are called, and
// the tables that point to many of its rows are not. A login that is there is left alone.
func TestDAT04_1_CopyOfAUserThatEnters(t *testing.T) {
	const schema = `CREATE TABLE people (pid text PRIMARY KEY, mail text NOT NULL UNIQUE, nick text NOT NULL UNIQUE,
  role text NOT NULL, active boolean NOT NULL);
CREATE TABLE keys (id integer PRIMARY KEY AUTOINCREMENT, person text NOT NULL REFERENCES people(pid),
  secret text NOT NULL, serial text NOT NULL UNIQUE);
CREATE TABLE orders (id integer PRIMARY KEY AUTOINCREMENT, person text NOT NULL REFERENCES people(pid));`
	db := openLiteWith(t, schema, "?_pragma=foreign_keys(1)")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	for _, sql := range []string{"INSERT INTO people VALUES ('k1','ok@b.c','ok','clerk',1)",
		"INSERT INTO keys (person, secret, serial) VALUES ('k1','h4sh','S1')",
		"INSERT INTO orders (person) VALUES ('k1'),('k1')"} {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}

	copied, err := synth.CloneUser(ctx, cfg, "ok@b.c", synth.User{Login: "admin@b.c", Role: "admin"})

	require.NoError(t, err)
	assert.True(t, copied)
	assert.Equal(t, []string{"admin|h4sh|0"}, column(t, db, `SELECT role || '|' || secret || '|' ||
  (SELECT count(*) FROM orders o WHERE o.person=p.pid) FROM people p JOIN keys k ON k.person=p.pid
  WHERE mail='admin@b.c'`))

	assert.Equal(t, []string{"0"}, column(t, db, "SELECT count(*) FROM keys WHERE serial='admin@b.c'"))

	copied, err = synth.CloneUser(ctx, cfg, "ok@b.c", synth.User{Login: "admin@b.c", Role: "admin"})
	require.NoError(t, err)
	assert.False(t, copied)
}

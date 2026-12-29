package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-04.1: with a table of accounts for each kind of person, the user of the other kind goes to its own table,
// with the password that is known to work, and the table of the one that enters does not get it (WorkHub-AI).
func TestDAT04_1_UserInTheOtherTableOfAccounts(t *testing.T) {
	const schema = `CREATE TABLE admin (id integer PRIMARY KEY AUTOINCREMENT, admin_id text NOT NULL UNIQUE,
  password_hash text NOT NULL);
CREATE TABLE employees (id integer PRIMARY KEY AUTOINCREMENT, employee_id text NOT NULL UNIQUE, name text NOT NULL,
  password_hash text NOT NULL);
CREATE TABLE notes (id integer PRIMARY KEY AUTOINCREMENT, title text NOT NULL);`
	db := openLiteWith(t, schema, "")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	for _, sql := range []string{"INSERT INTO admin (admin_id, password_hash) VALUES ('boss','h4sh')",
		"INSERT INTO employees (employee_id, name, password_hash) VALUES ('e1','Ana','other')"} {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}

	for range 2 { // the second time its row is there
		n, err := synth.PlaceUser(ctx, cfg, "boss", synth.User{Login: "clerk", Role: "employee"})
		require.NoError(t, err)
		assert.Equal(t, 1, n)
	}

	assert.Equal(t, []string{"e1|other", "clerk|h4sh"}, column(t, db,
		"SELECT employee_id || '|' || password_hash FROM employees ORDER BY id"))
	assert.Equal(t, []string{"boss"}, column(t, db, "SELECT admin_id FROM admin"))
}

// CA-DAT-04.1: with only one table of accounts there is no other place for a user.
func TestDAT04_1_OnlyOneTableOfAccounts(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE users (id integer PRIMARY KEY AUTOINCREMENT, username text NOT NULL UNIQUE,
  password text NOT NULL);`, "")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	_, err := db.Query(ctx, "INSERT INTO users (username, password) VALUES ('boss','h4sh')")
	require.NoError(t, err)

	n, err := synth.PlaceUser(ctx, cfg, "boss", synth.User{Login: "clerk", Role: "employee"})

	require.NoError(t, err)
	assert.Zero(t, n)
}

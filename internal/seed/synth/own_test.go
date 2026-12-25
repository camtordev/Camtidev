package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1, CA-DAT-04.1: the test users own rows of each generated table with an owner, one when the table lets a
// user have one; the column of who checked a row, and the tables of the roles, stay as they were.
func TestDAT04_1_TestUsersOwnRows(t *testing.T) {
	db, cfg, rep := filled(t, people+`
CREATE TABLE accounts (id integer PRIMARY KEY AUTOINCREMENT, name varchar(20) NOT NULL,
  reviewed_by integer REFERENCES users(id), user_id integer NOT NULL REFERENCES users(id));
CREATE TABLE profiles (id integer PRIMARY KEY AUTOINCREMENT, user_id integer NOT NULL UNIQUE REFERENCES users(id));
CREATE TABLE user_roles (id integer PRIMARY KEY AUTOINCREMENT, user_id integer NOT NULL REFERENCES users(id));
CREATE TABLE cities (id integer PRIMARY KEY AUTOINCREMENT, name varchar(20) NOT NULL);`)
	ctx := context.Background()
	for _, login := range []string{"ana@b.c", "leo@b.c"} {
		_, err := db.Query(ctx, "INSERT INTO users (email, password) VALUES ('"+login+"', 'x')")
		require.NoError(t, err)
	}
	roles := column(t, db, "SELECT user_id FROM user_roles ORDER BY id")
	reviewers := column(t, db, "SELECT coalesce(reviewed_by, 0) FROM accounts ORDER BY id")

	owned, err := synth.Own(ctx, cfg, rep.Tables, []string{"ana@b.c", "leo@b.c", "nobody@b.c"})

	require.NoError(t, err)
	assert.Equal(t, 2, owned)
	for _, login := range []string{"ana@b.c", "leo@b.c"} {
		mine := func(table string) []string {
			return column(t, db, "SELECT count(*) FROM "+table+
				" WHERE user_id=(SELECT id FROM users WHERE email='"+login+"')")
		}
		assert.Equal(t, []string{"5"}, mine("accounts"), login)
		assert.Equal(t, []string{"1"}, mine("profiles"), login)
	}
	assert.Equal(t, roles, column(t, db, "SELECT user_id FROM user_roles ORDER BY id"))
	assert.Equal(t, reviewers, column(t, db, "SELECT coalesce(reviewed_by, 0) FROM accounts ORDER BY id"))
}

// CA-DAT-04.1: what an application keeps of the users of a role, in a table with its name, is for the user of that
// role, and each one gets a row when there are fewer than users: a student without its record could not sign in
// (cbt-flask).
func TestDAT04_1_RecordOfTheRole(t *testing.T) {
	db, cfg, rep := filled(t, people+`
CREATE TABLE students (id integer PRIMARY KEY AUTOINCREMENT, code varchar(20) NOT NULL UNIQUE,
  user_id integer UNIQUE REFERENCES users(id));
CREATE TABLE profiles (id integer PRIMARY KEY AUTOINCREMENT, user_id integer NOT NULL UNIQUE REFERENCES users(id));`)
	ctx := context.Background()
	query := func(sql string) {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}
	for _, login := range []string{"ana@b.c", "leo@b.c"} {
		query("INSERT INTO users (email, password) VALUES ('" + login + "', 'x')")
	}
	for _, table := range []string{"students", "profiles"} { // as when the project brought a single user
		query("DELETE FROM " + table + " WHERE id > (SELECT min(id) FROM " + table + ")")
	}
	cfg.RoleOf = map[string]string{"ana@b.c": "admin", "leo@b.c": "student"}

	_, err := synth.Own(ctx, cfg, rep.Tables, []string{"ana@b.c", "leo@b.c"})

	require.NoError(t, err)
	owners := func(table string) []string {
		return column(t, db, "SELECT u.email FROM "+table+" t JOIN users u ON u.id=t.user_id "+
			"WHERE u.email LIKE '%@b.c' ORDER BY u.email")
	}
	assert.Equal(t, []string{"leo@b.c"}, owners("students"))
	assert.Equal(t, []string{"ana@b.c", "leo@b.c"}, owners("profiles"))
}

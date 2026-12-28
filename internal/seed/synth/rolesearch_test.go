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

// CA-DAT-04.1: a role that is a row between the user and a small table is found too, and one with more data of its own,
// as an order, is not touched.
func TestDAT04_1_RolesInATableBetween(t *testing.T) {
	const schema = `CREATE TABLE people (id integer PRIMARY KEY, mail text NOT NULL UNIQUE);
CREATE TABLE powers (id integer PRIMARY KEY, title text NOT NULL);
CREATE TABLE people_powers (person integer NOT NULL REFERENCES people(id), power integer NOT NULL REFERENCES powers(id),
  PRIMARY KEY (person, power));
CREATE TABLE orders (person integer NOT NULL REFERENCES people(id), power integer NOT NULL REFERENCES powers(id),
  total integer NOT NULL, PRIMARY KEY (person, power));`
	db := openLiteWith(t, schema, "?_pragma=foreign_keys(1)")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	for _, sql := range []string{"INSERT INTO people VALUES (7,'a@b.c')", "INSERT INTO powers VALUES (1,'x'),(2,'y')",
		"INSERT INTO people_powers VALUES (7,1)"} {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}

	got, err := synth.RoleChanges(ctx, cfg, "a@b.c", synth.User{Login: "a@b.c", Role: "admin"})

	require.NoError(t, err)
	require.Equal(t, []synth.RoleChange{{Table: "people_powers", Key: "7", Column: "power", Value: "2",
		User: "person"}}, got)
	require.NoError(t, synth.ChangeRole(ctx, cfg, got[0], false))
	assert.Equal(t, []string{"1", "2"}, column(t, db, "SELECT power FROM people_powers ORDER BY 1"))
	require.NoError(t, synth.ChangeRole(ctx, cfg, got[0], true))
	assert.Equal(t, []string{"1"}, column(t, db, "SELECT power FROM people_powers"))
}

// CA-DAT-03.1: with a table for each kind of user, each test user is in the one of its role, by the code with which
// that table tells its rows apart.
func TestDAT03_1_ATableForEachKindOfUser(t *testing.T) {
	const schema = `CREATE TABLE admin (id integer PRIMARY KEY AUTOINCREMENT, admin_id text UNIQUE NOT NULL,
  password_hash text NOT NULL);
CREATE TABLE employees (id integer PRIMARY KEY AUTOINCREMENT, employee_id text UNIQUE NOT NULL, email text,
  password_hash text NOT NULL);`
	db := openLiteWith(t, schema, "")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	for _, sql := range []string{"INSERT INTO admin (admin_id, password_hash) VALUES ('boss','h')",
		"INSERT INTO employees (employee_id, password_hash) VALUES ('e1','h')"} {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}
	for role, table := range map[string]string{"admin": "admin", "employee": "employees"} {
		got, err := synth.TakeUser(ctx, cfg, nil, synth.User{Login: "demo-" + role, Password: "x", Role: role}, 0)
		require.NoError(t, err)
		assert.Equal(t, table, got)
	}
	assert.Equal(t, []string{"boss", "demo-admin"}, column(t, db, "SELECT admin_id FROM admin ORDER BY id"))
	assert.Equal(t, []string{"e1", "demo-employee"}, column(t, db, "SELECT employee_id FROM employees ORDER BY id"))
}

// CA-DAT-04.1: when the code compares the role with another way to write it, the name of its row is changed to it.
func TestDAT04_1_TheNameOfTheRoleAsTheCodeWritesIt(t *testing.T) {
	const schema = `CREATE TABLE people (id integer PRIMARY KEY, mail text NOT NULL UNIQUE, role_id integer NOT NULL
  REFERENCES roles(id));
CREATE TABLE roles (id integer PRIMARY KEY, name varchar(12) NOT NULL);`
	db := openLiteWith(t, schema, "")
	ctx, cfg := context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db}
	_, err := db.Query(ctx, "INSERT INTO roles VALUES (1,'admin'); INSERT INTO people VALUES (7,'a@b.c',1)")
	require.NoError(t, err)

	got, err := synth.RoleChanges(ctx, cfg, "a@b.c", synth.User{Login: "a@b.c", Role: "admin",
		Spellings: []string{"ROLE_ADMIN", "admin", "Administrators only"}})

	require.NoError(t, err)
	assert.Equal(t, []synth.RoleChange{{Table: "roles", Key: "1", Column: "name", Value: "ROLE_ADMIN", Old: "admin"}},
		got)
}

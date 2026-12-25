package synth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

const people = `CREATE TABLE users (id integer PRIMARY KEY AUTOINCREMENT, email varchar(200) NOT NULL UNIQUE,
  password varchar(60) NOT NULL);`

func filled(t *testing.T, schema string) (liteDB, synth.Config, *synth.Report) {
	t.Helper()
	db := openLiteWith(t, schema, "?_pragma=foreign_keys(1)")
	cfg := synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 12, Lang: "en",
		Roles: []string{"admin", "editor"}, RoleWords: []string{"Administrator", "guest", "ADMIN", "guest user name"}}
	rep, err := synth.Run(context.Background(), cfg)
	require.NoError(t, err)
	return db, cfg, rep
}

func column(t *testing.T, db liteDB, sql string) []string {
	t.Helper()
	out, err := db.Query(context.Background(), sql)
	require.NoError(t, err)
	return strings.Fields(out)
}

// CA-DAT-03.1, CA-DAT-04.1: the table of the roles has the ones of config.yml, as the code writes them, and the others
// of the code, each one once; the test user gets the key of its own.
func TestDAT04_1_TableWithTheRolesOfTheProject(t *testing.T) {
	db, cfg, rep := filled(t, `CREATE TABLE roles (id integer PRIMARY KEY AUTOINCREMENT,
  name varchar(13) NOT NULL UNIQUE, slug varchar(20) NOT NULL, guard_name varchar(20) NOT NULL);
CREATE TABLE job_types (id integer PRIMARY KEY AUTOINCREMENT, name varchar(40) NOT NULL);`+
		strings.Replace(people, "password varchar(60) NOT NULL", "password varchar(60) NOT NULL, "+
			"role_id integer NOT NULL REFERENCES roles(id)", 1))

	assert.Equal(t, []string{"ADMIN", "editor", "guest"}, column(t, db, "SELECT name FROM roles ORDER BY id"))
	assert.Equal(t, []string{"ADMIN", "editor", "guest"}, column(t, db, "SELECT slug FROM roles ORDER BY id"))
	assert.Equal(t, []string{"web"}, column(t, db, "SELECT DISTINCT guard_name FROM roles"))
	assert.Equal(t, []string{"12"}, column(t, db, "SELECT count(*) FROM job_types"), "not the roles of the users")

	table, err := synth.TakeUser(context.Background(), cfg, rep.Tables, synth.User{Login: "a@b.c", Password: "x",
		Role: "editor"}, 4)

	require.NoError(t, err)
	assert.Equal(t, "users", table)
	assert.Equal(t, []string{"2"}, column(t, db, "SELECT role_id FROM users WHERE email='a@b.c'"))
}

// CA-DAT-04.1: in a table between users and roles that Bunji filled, a test user has its role and no other, also when
// it had none there; the rest keep theirs.
func TestDAT04_1_RoleInATableBetween(t *testing.T) {
	const roles = `CREATE TABLE roles (id integer PRIMARY KEY AUTOINCREMENT, name varchar(40) NOT NULL);`
	for name, schema := range map[string]string{
		"keys": `CREATE TABLE between_them (user_id integer NOT NULL REFERENCES users(id),
  role_id integer NOT NULL REFERENCES roles(id), note varchar(20) NOT NULL, PRIMARY KEY (user_id, role_id));`,
		"own key": `CREATE TABLE between_them (id integer PRIMARY KEY AUTOINCREMENT, user_id integer NOT NULL
  REFERENCES users(id), role_id integer NOT NULL REFERENCES roles(id), note varchar(20) NOT NULL);`,
	} {
		db, cfg, rep := filled(t, roles+people+schema)
		ctx := context.Background()
		before := column(t, db, "SELECT count(*) FROM between_them WHERE user_id NOT IN (1, 99)")
		_, err := db.Query(ctx, "UPDATE users SET email='old@b.c' WHERE id=1")
		require.NoError(t, err)
		_, err = db.Query(ctx, "INSERT INTO users (id, email, password) VALUES (99, 'new@b.c', 'x')")
		require.NoError(t, err)

		for _, login := range []string{"old@b.c", "new@b.c", "new@b.c"} {
			require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, synth.User{Login: login, Role: "editor"}), name)
		}

		for _, id := range []string{"1", "99"} {
			assert.Equal(t, []string{"2"}, column(t, db, "SELECT role_id FROM between_them WHERE user_id="+id), name)
		}
		assert.Equal(t, before, column(t, db, "SELECT count(*) FROM between_them WHERE user_id NOT IN (1, 99)"), name)
	}
}

// CA-DAT-04.1: the table of the permissions of Laravel names the class of the user; one with the data of the project
// stays as it is, and so does everything for a role that is not there.
func TestDAT04_1_RolesOfLaravel(t *testing.T) {
	const schema = `CREATE TABLE roles (id integer PRIMARY KEY AUTOINCREMENT, name varchar(40) NOT NULL);
CREATE TABLE model_has_roles (role_id integer NOT NULL REFERENCES roles(id), model_type varchar(80) NOT NULL,
  model_id integer NOT NULL, PRIMARY KEY (role_id, model_id, model_type));` + people
	db, cfg, rep := filled(t, schema)
	ctx := context.Background()
	_, err := db.Query(ctx, "INSERT INTO users (id, email, password) VALUES (99, 'new@b.c', 'x')")
	require.NoError(t, err)
	mine := "SELECT role_id, model_type FROM model_has_roles WHERE model_id=99"
	user := synth.User{Login: "new@b.c", Role: "admin", Model: `App\Models\User`}

	require.NoError(t, synth.GiveRole(ctx, cfg, []synth.TableReport{{Name: "model_has_roles", Skipped: true}}, user))
	assert.Empty(t, column(t, db, mine))
	require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, synth.User{Login: "new@b.c", Role: "nobody"}))
	assert.Empty(t, column(t, db, mine))
	require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, synth.User{Login: "lost@b.c", Role: "admin"}))
	require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, user))
	assert.Equal(t, []string{"1", `App\Models\User`}, column(t, db, mine))
}

// CA-DAT-03.1: without roles in config.yml the table gets the usual rows, and with only one it has another beside it.
func TestDAT03_1_RowsOfATableOfRoles(t *testing.T) {
	const schema = `CREATE TABLE user_types (id integer PRIMARY KEY AUTOINCREMENT, title varchar(40) NOT NULL);`
	names := func(roles ...string) []string {
		db := openLiteWith(t, schema, "")
		_, err := synth.Run(context.Background(), synth.Config{Engine: synth.EngineSQLite, Runner: db, Seed: 3, Rows: 5,
			Lang: "es", Roles: roles})
		require.NoError(t, err)
		return column(t, db, "SELECT title FROM user_types ORDER BY id")
	}
	assert.Equal(t, []string{"admin", "usuario"}, names("admin"))
	assert.Greater(t, len(names()), 4)
}

// CA-DAT-04.1: an administrator that the command of the framework created is also one in the column that says it
// (online-voting-system); any other user is left as it is.
func TestDAT04_1_ColumnOfTheAdministrators(t *testing.T) {
	db, cfg, rep := filled(t, strings.Replace(people, "password varchar(60) NOT NULL",
		"password varchar(60) NOT NULL, is_admin tinyint(1) NOT NULL DEFAULT 0", 1))
	ctx := context.Background()
	for i, role := range []string{"admin", "voter"} {
		_, err := db.Query(ctx, "UPDATE users SET is_admin=0, email='"+role+"@b.c' WHERE id="+string(rune('1'+i)))
		require.NoError(t, err)
		require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, synth.User{Login: role + "@b.c", Role: role}))
	}
	assert.Equal(t, []string{"1", "0"}, column(t, db, "SELECT is_admin FROM users WHERE id<3 ORDER BY id"))
}

package synth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1: the values of an ENUM of MySQL and of a type of PostgreSQL are the ones that their column allows.
func TestDAT03_1_ValuesOfANativeEnum(t *testing.T) {
	for engine, list := range map[string]string{synth.EngineMySQL: `enum('admin','it''s','user')`,
		synth.EnginePostgres: `'admin','it''s','user'`} {
		db := &userDB{columns: tsv("users", "role", "enum", "NO", "", "", "0", "", list) + "\n" +
			tsv("users", "name", "varchar", "NO", "", "", "20", "", "")}

		schema, err := synth.Introspect(context.Background(), db, engine, "app")

		require.NoError(t, err)
		require.Len(t, schema.Tables, 1)
		assert.Equal(t, []string{"admin", "it's", "user"}, schema.Tables[0].Columns[0].Enum, engine)
		assert.Empty(t, schema.Tables[0].Columns[1].Enum)
		assert.Contains(t, db.asked, map[string]string{synth.EngineMySQL: "column_type",
			synth.EnginePostgres: "pg_enum"}[engine])
	}
}

// roleDB is a database where the role of a user is in another table.
type roleDB struct {
	columns, fks, roles string
	refuse              string
	updates             []string
}

func (d *roleDB) Query(_ context.Context, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "information_schema.columns"):
		return d.columns, nil
	case strings.Contains(sql, "referenced_table_name"):
		return d.fks, nil
	case strings.Contains(sql, "COUNT(*)"):
		return "0\n", nil
	case strings.Contains(sql, "FROM `roles`"):
		return d.roles, nil
	case strings.HasPrefix(sql, "SELECT `id`"):
		return "7\n", nil
	case strings.HasPrefix(sql, "UPDATE"):
		d.updates = append(d.updates, sql)
		if d.refuse != "" && strings.Contains(sql, d.refuse) {
			return "", assert.AnError
		}
	}
	return "", nil
}

func usersWith(columns ...string) string {
	return strings.Join(append([]string{tsv("roles", "id", "int", "NO", "PRI", "auto", "0"),
		tsv("roles", "name", "varchar", "NO", "", "", "20"), tsv("users", "id", "int", "NO", "PRI", "auto", "0"),
		tsv("users", "email", "varchar", "NO", "", "", "200"),
		tsv("users", "password", "varchar", "NO", "", "", "60")}, columns...), "\n")
}

func updatesOf(t *testing.T, db *roleDB, u synth.User) []string {
	t.Helper()
	u.Login, u.Password = "a@b.c", "x"
	table, err := synth.TakeUser(context.Background(),
		synth.Config{Engine: synth.EngineMySQL, Database: "app", Runner: db},
		[]synth.TableReport{{Name: "users", Rows: 5}}, u, 0)
	require.NoError(t, err)
	require.Equal(t, "users", table)
	return db.updates
}

// CA-DAT-04.1: a role in another table is the key of its row there, and one that is not there changes nothing.
func TestDAT04_1_RoleInAnotherTable(t *testing.T) {
	const plain = "UPDATE `users` SET `email`='a@b.c', `password`='x'"
	const rows = "3\tEditor\n5\tAdministrator\n"
	byKey := usersWith(tsv("users", "role_id", "int", "NO", "", "", "0"))
	fk := tsv("users", "role_id", "roles", "id")

	assert.Equal(t, []string{plain + ", `role_id`='5' WHERE `id`='7'"},
		updatesOf(t, &roleDB{columns: byKey, fks: fk, roles: rows}, synth.User{Role: "admin"}))
	assert.Equal(t, []string{plain + ", `role_id`='3' WHERE `id`='7'"},
		updatesOf(t, &roleDB{columns: byKey, roles: rows}, synth.User{Role: "editor"}), "without a foreign key")
	assert.Equal(t, []string{plain + " WHERE `id`='7'"},
		updatesOf(t, &roleDB{columns: byKey, fks: fk, roles: rows}, synth.User{Role: "guest"}))
	text := usersWith(tsv("users", "role", "varchar", "NO", "", "", "20"))
	assert.Equal(t, []string{plain + ", `role`='Administrator' WHERE `id`='7'"},
		updatesOf(t, &roleDB{columns: text, fks: tsv("users", "role", "roles", "name"), roles: "Administrator\t" +
			"Administrator\n"}, synth.User{Role: "admin"}))
}

// CA-DAT-04.1: a role in a text or in a list of values is written as the application writes it, and a database that
// refuses it still gets the user.
func TestDAT04_1_WordOfTheRole(t *testing.T) {
	text := usersWith(tsv("users", "role", "varchar", "NO", "", "", "20"))
	last := func(updates []string) string { return updates[len(updates)-1] }

	assert.Contains(t, last(updatesOf(t, &roleDB{columns: text},
		synth.User{Role: "admin", Words: []string{"submit", "ROLE_ADMIN"}})), "`role`='ROLE_ADMIN'")
	assert.Contains(t, last(updatesOf(t, &roleDB{columns: text},
		synth.User{Role: "admin", Words: []string{"Administrator", "admin"}})), "`role`='admin'")
	assert.Contains(t, last(updatesOf(t, &roleDB{columns: text},
		synth.User{Role: "admin", Words: []string{"submit"}})), "`role`='admin'")
	enum := usersWith(tsv("users", "role", "enum", "NO", "", "", "0", "", "enum('client','administrator')"))
	assert.Contains(t, last(updatesOf(t, &roleDB{columns: enum}, synth.User{Role: "admin"})),
		"`role`='administrator'")
	refused := updatesOf(t, &roleDB{columns: text, refuse: "`role`"}, synth.User{Role: "admin"})
	require.Len(t, refused, 2)
	assert.NotContains(t, refused[1], "`role`")
}

package synth_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// userDB is a database with a table of users whose rows Run generated.
type userDB struct {
	columns string
	exists  bool
	updates []string
	// asked is the query of the columns.
	asked string
}

func (d *userDB) Query(_ context.Context, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "information_schema.columns"):
		d.asked = sql
		return d.columns, nil
	case strings.Contains(sql, "COUNT(*)"):
		if d.exists {
			return "1\n", nil
		}
		return "0\n", nil
	case strings.HasPrefix(sql, "SELECT `id`"):
		return "7\n", nil
	case strings.HasPrefix(sql, "UPDATE"):
		d.updates = append(d.updates, sql)
	}
	return "", nil
}

// CA-DAT-04.1: an application without a command to create users gets the test user in a generated row, with its role
// and active (wde-online-shop).
func TestDAT04_1_UserInAGeneratedRow(t *testing.T) {
	db := &userDB{columns: tsv("users", "id", "int", "NO", "PRI", "auto", "0") + "\n" +
		tsv("users", "email", "varchar", "NO", "", "", "200") + "\n" +
		tsv("users", "password", "varchar", "YES", "", "", "60") + "\n" +
		tsv("users", "is_admin", "tinyint", "NO", "", "", "0") + "\n" +
		tsv("users", "role", "varchar", "NO", "", "", "20")}
	cfg := synth.Config{Engine: synth.EngineMySQL, Database: "app", Runner: db}
	take := func(tables []synth.TableReport, u synth.User) string {
		table, err := synth.TakeUser(context.Background(), cfg, tables, u, 1)
		require.NoError(t, err)
		return table
	}
	filled := []synth.TableReport{{Name: "users", Rows: 20}}
	admin := synth.User{Login: "a@b.c", Password: "$2a$x", Role: "admin"}

	assert.Equal(t, "users", take(filled, admin))
	assert.Equal(t, []string{"UPDATE `users` SET `email`='a@b.c', `password`='$2a$x', `is_admin`=TRUE, " +
		"`role`='admin' WHERE `id`='7'"}, db.updates)

	db.updates = nil
	assert.Empty(t, take([]synth.TableReport{{Name: "users", Rows: 20, Skipped: true}}, admin), "rows of the project")
	assert.Empty(t, take([]synth.TableReport{{Name: "users", Rows: 1}}, admin), "not enough rows")
	assert.Empty(t, take(filled, synth.User{Login: "a@b.c", Password: strings.Repeat("x", 61)}), "it does not fit")
	db.exists = true
	assert.Equal(t, "users", take(filled, admin))
	assert.Empty(t, db.updates, "it was there already")
}

// CA-DAT-03.1: a MySQL that has no check constraints is one without checks (crud_application).
func TestDAT03_1_MySQLWithoutChecks(t *testing.T) {
	schema, err := synth.Introspect(context.Background(), oldMySQL{}, synth.EngineMySQL, "app")
	require.NoError(t, err)
	assert.Len(t, schema.Tables, 1)
}

type oldMySQL struct{}

func (oldMySQL) Query(_ context.Context, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "check_constraints"):
		return "", errors.New("ERROR 1109 (42S02) at line 1: Unknown table 'check_constraints' in information_schema")
	case strings.Contains(sql, "information_schema.columns"):
		return tsv("t", "id", "int", "NO", "PRI", "auto", "0"), nil
	}
	return "", nil
}

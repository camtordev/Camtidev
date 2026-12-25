package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-04.1: with a table for the administrators and another for the customers, each test user goes to the one of its
// role, whatever their order.
func TestDAT04_1_TableOfTheRole(t *testing.T) {
	columns := ""
	for _, table := range []string{"admins", "customers", "users"} {
		columns += tsv(table, "id", "int", "NO", "PRI", "auto", "0") + "\n" +
			tsv(table, "email", "varchar", "NO", "", "", "200") + "\n" +
			tsv(table, "password", "varchar", "NO", "", "", "60") + "\n"
	}
	db := &userDB{columns: columns}
	cfg := synth.Config{Engine: synth.EngineMySQL, Database: "app", Runner: db}
	filled := []synth.TableReport{{Name: "admins", Rows: 5}, {Name: "customers", Rows: 5}, {Name: "users", Rows: 5}}
	for role, want := range map[string]string{"admin": "admins", "customer": "customers", "user": "users",
		"editor": "users"} {
		got, err := synth.TakeUser(context.Background(), cfg, filled, synth.User{Login: "a@b.c", Role: role}, 0)
		require.NoError(t, err)
		assert.Equal(t, want, got, role)
	}
}

// CA-DAT-04.1: without any table called as the users, the one with an address and a password is theirs (courier).
func TestDAT04_1_UsersInATableWithAnotherName(t *testing.T) {
	columns := ""
	for _, table := range []string{"employee", "registation"} {
		columns += tsv(table, "id", "bigint", "NO", "PRI", "auto", "0") + "\n" +
			tsv(table, "email", "varchar", "NO", "", "", "200") + "\n"
	}
	columns += tsv("registation", "password", "varchar", "NO", "", "", "60") + "\n"
	cfg := synth.Config{Engine: synth.EngineMySQL, Database: "app", Runner: &userDB{columns: columns}}

	got, err := synth.TakeUser(context.Background(), cfg, []synth.TableReport{{Name: "employee", Rows: 5},
		{Name: "registation", Rows: 5}}, synth.User{Login: "a@b.c", Role: "user"}, 0)

	require.NoError(t, err)
	assert.Equal(t, "registation", got)
}

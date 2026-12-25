package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-04.1: among the users that the project brought, a test user is one more, with its role and what must be
// unique; the rows of the author do not change, and a login that is already there is theirs (The Story Vault).
func TestDAT04_1_TestUserBesideTheOnesOfTheProject(t *testing.T) {
	db := openLiteWith(t, `CREATE TABLE main_user (id integer PRIMARY KEY AUTOINCREMENT, name varchar(100) NOT NULL,
  email varchar(254) NOT NULL UNIQUE, phone varchar(9) NOT NULL UNIQUE, password varchar(100) NOT NULL,
  role varchar(20) NOT NULL);
INSERT INTO main_user (name, email, phone, password, role) VALUES ('Eva', 'eva@b.c', '1', 'x', 'admin');`,
		"?_pragma=foreign_keys(1)")
	cfg := synth.Config{Engine: synth.EngineSQLite, Runner: db}
	ctx := context.Background()
	user := synth.User{Login: "ana@example.com", Password: "secret", Role: "user"}

	table, err := synth.TakeUser(ctx, cfg, nil, user, 0)

	require.NoError(t, err)
	assert.Equal(t, "main_user", table)
	assert.Equal(t, []string{"Eva", "secret", "user"},
		column(t, db, "SELECT name, password, role FROM main_user WHERE email='ana@example.com'"))
	assert.Equal(t, []string{"1", "x", "admin"},
		column(t, db, "SELECT phone, password, role FROM main_user WHERE email='eva@b.c'"))

	table, err = synth.TakeUser(ctx, cfg, nil, synth.User{Login: "eva@b.c", Password: "y"}, 0)
	require.NoError(t, err)
	assert.Empty(t, table)
	assert.Equal(t, []string{"2"}, column(t, db, "SELECT count(*) FROM main_user"))
}

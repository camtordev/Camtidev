package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// The tables of better-auth: the user has no password, its account with the provider "credential" has it.
const betterAuth = `CREATE TABLE "user" (id text PRIMARY KEY, name text NOT NULL, email text NOT NULL UNIQUE,
  emailVerified boolean NOT NULL, role text, createdAt date NOT NULL, updatedAt date NOT NULL);
CREATE TABLE account (id text PRIMARY KEY, accountId text NOT NULL, providerId text NOT NULL,
  userId text NOT NULL REFERENCES "user"(id), password text, accessToken text, createdAt date NOT NULL,
  updatedAt date NOT NULL);`

// CA-DAT-04.1 (E-109): with better-auth, a test user takes a generated user and gets one account with its password, of
// the provider "credential", with the mail confirmed; a second time it is the same user and the same account.
func TestDAT04_1_UserOfBetterAuth(t *testing.T) {
	db, cfg, rep := filled(t, betterAuth)
	ctx := context.Background()
	u := synth.User{Login: "a@b.c", Password: "scrypt-hash", Role: "admin"}

	for range 2 {
		table, err := synth.TakeUser(ctx, cfg, rep.Tables, u, 3)
		require.NoError(t, err)
		assert.Equal(t, "user", table)
	}

	id := column(t, db, `SELECT id FROM "user" WHERE email='a@b.c'`)
	require.Len(t, id, 1)
	assert.Equal(t, []string{"1"}, column(t, db, `SELECT emailVerified FROM "user" WHERE email='a@b.c'`))
	assert.Equal(t, []string{"credential|scrypt-hash|" + id[0]},
		column(t, db, `SELECT providerId || '|' || password || '|' || accountId FROM account WHERE userId='`+id[0]+`'`))
	assert.Equal(t, []string{"1"}, column(t, db, `SELECT count(*) FROM account WHERE password='scrypt-hash'`))
}

// CA-DAT-04.1 (E-109): the authorities of Spring Security get the role with ROLE_, by the name of the user, and the
// roles of an @ElementCollection of JPA the role as the code writes it; the test user keeps only that one.
func TestDAT04_1_RolesAsTextOfSpring(t *testing.T) {
	const security = `CREATE TABLE users (username varchar(50) PRIMARY KEY, password varchar(100) NOT NULL,
  enabled boolean NOT NULL);
CREATE TABLE authorities (username varchar(50) NOT NULL REFERENCES users(username),
  authority varchar(50) NOT NULL);`
	const collection = `CREATE TABLE users (id integer PRIMARY KEY AUTOINCREMENT, email varchar(200) NOT NULL UNIQUE,
  password varchar(60) NOT NULL);
CREATE TABLE user_roles (user_id integer NOT NULL REFERENCES users(id), roles varchar(255));`
	ctx := context.Background()

	db, cfg, rep := filled(t, security)
	u := synth.User{Login: "ana", Password: "x", Role: "admin"}
	_, err := synth.TakeUser(ctx, cfg, rep.Tables, u, 2)
	require.NoError(t, err)
	require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, u))
	assert.Equal(t, []string{"ROLE_ADMIN"}, column(t, db, "SELECT authority FROM authorities WHERE username='ana'"))

	db, cfg, rep = filled(t, collection)
	u = synth.User{Login: "a@b.c", Password: "x", Role: "editor"}
	_, err = synth.TakeUser(ctx, cfg, rep.Tables, u, 2)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, u))
	}
	assert.Equal(t, []string{"EDITOR"}, column(t, db,
		"SELECT roles FROM user_roles WHERE user_id=(SELECT id FROM users WHERE email='a@b.c')"))
}

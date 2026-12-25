package synth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-04.1: the account of a test user is confirmed, active and not locked, in its row and in its profile
// (Django-eCommerce-Website, rails-base-app); the ones of the others stay as they are.
func TestDAT04_1_AccountsThatCanSignIn(t *testing.T) {
	db, cfg, rep := filled(t, `CREATE TABLE users (id integer PRIMARY KEY AUTOINCREMENT, email varchar(200) NOT NULL,
  encrypted_password varchar(60) NOT NULL, confirmed_at datetime, locked_at datetime);
CREATE TABLE profiles (id integer PRIMARY KEY AUTOINCREMENT, user_id integer NOT NULL REFERENCES users(id),
  is_email_verified boolean NOT NULL);`)
	ctx := context.Background()
	for _, sql := range []string{"UPDATE users SET confirmed_at=NULL, locked_at='2024-01-01'",
		"UPDATE users SET email='a@b.c' WHERE id=2", "UPDATE profiles SET is_email_verified=0"} {
		_, err := db.Query(ctx, sql)
		require.NoError(t, err)
	}

	_, err := synth.Own(ctx, cfg, rep.Tables, []string{"a@b.c"})

	require.NoError(t, err)
	assert.Equal(t, []string{"2"},
		column(t, db, "SELECT id FROM users WHERE confirmed_at IS NOT NULL AND locked_at IS NULL"))
	assert.Equal(t, []string{"2"}, column(t, db, "SELECT DISTINCT user_id FROM profiles WHERE is_email_verified"))
}

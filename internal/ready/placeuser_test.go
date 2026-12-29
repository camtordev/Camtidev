package ready_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ready"
	"github.com/camtordev/bunji/internal/seed"
)

// kinds is an application with a login and a table for each kind of person. A copy of the administrator enters too, by
// the login of the administrators.
type kinds struct {
	signUps
	tables         int
	copied, placed bool
}

func (k *kinds) Check(context.Context, []seed.UserRecord) ([]explore.Login, error) {
	clerk := explore.Login{Role: "clerk", Page: "/admin", Error: "login rejected: HTTP 401 at /admin",
		Refused: []string{"/admin", "/clerks"}}
	if k.placed {
		clerk = explore.Login{Role: "clerk", OK: true, Page: "/clerks"}
	} else if k.copied {
		clerk = explore.Login{Role: "clerk", OK: true, Page: "/admin"}
	}
	clerk.Login = "clerk"
	return []explore.Login{{Role: "admin", Login: "boss", OK: true, Page: "/admin"}, clerk}, nil
}

func (k *kinds) CloneUser(context.Context, seed.UserRecord, seed.UserRecord) (bool, error) {
	k.copied = true
	return true, nil
}

func (k *kinds) PlaceUser(context.Context, seed.UserRecord, seed.UserRecord) (int, error) {
	k.placed = k.tables > 1
	return k.tables - 1, nil
}

// HU-DAT-04: a login that takes nobody has its own users, so the one of that role goes to their table; a copy of the
// administrator would enter as one more administrator. With one table for all, the copy is right.
func TestDAT04_ALoginThatTakesNobodyHasItsOwnUsers(t *testing.T) {
	leave := func(app *kinds) ready.Outcome {
		task := ready.Task{SrcDir: t.TempDir(), App: "app", Data: app, Users: []seed.UserRecord{
			{Role: "admin", Login: "boss", Password: "1"}, {Role: "clerk", Login: "clerk", Password: "2"}}}
		out, err := ready.New(nil, nil).Leave(context.Background(), task, app, app)
		require.NoError(t, err)
		require.Len(t, out.Commands, 1)
		assert.Equal(t, "1", out.Users[1].Password)
		return out
	}

	app := &kinds{tables: 2}
	out := leave(app)
	assert.Equal(t, "/clerks", out.Logins[1].Page)
	assert.True(t, out.Commands[0].Placed)
	assert.False(t, app.copied)

	app = &kinds{tables: 1}
	out = leave(app)
	assert.Equal(t, "/admin", out.Logins[1].Page)
	assert.False(t, out.Commands[0].Placed)
}

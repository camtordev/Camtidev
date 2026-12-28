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

// signUps is an application whose own sign-up is the only way to a user that enters. One login is taken.
type signUps struct {
	fakeContainers
	users map[string]string
	taken string
	roles []string
}

type fakeContainers struct{ ready.Containers }

func (s *signUps) Check(_ context.Context, users []seed.UserRecord) ([]explore.Login, error) {
	var out []explore.Login
	for _, u := range users {
		l := explore.Login{Role: u.Role, Login: u.Login, OK: s.users[u.Login] == u.Password}
		if !l.OK {
			l.Error = "login rejected: HTTP 200 at /login"
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *signUps) Enroll(_ context.Context, users []seed.UserRecord) (explore.Enrolled, error) {
	var out explore.Enrolled
	for _, u := range users {
		out.SignedUp = append(out.SignedUp, u.Role)
		if u.Login != s.taken {
			s.users[u.Login] = u.Password
		}
	}
	return out, nil
}

func (s *signUps) Prepare(context.Context, []seed.UserRecord) ([]string, error) { return nil, nil }

func (s *signUps) GiveRoles(_ context.Context, users []seed.UserRecord) error {
	for _, u := range users {
		s.roles = append(s.roles, u.Role+" "+u.Login)
	}
	return nil
}

// HU-DAT-04: without a model, the application creates the users that do not enter with its own sign-up, before
// anything is written in its tables. A login that is taken is changed for another, and it is kept for the exploration.
func TestDAT04_TheApplicationCreatesItsUsers(t *testing.T) {
	app := &signUps{users: map[string]string{}, taken: "a@b.test"}
	task := ready.Task{SrcDir: t.TempDir(), App: "app", Data: app, Users: []seed.UserRecord{
		{Role: "admin", Login: "a@b.test", Password: "1"}, {Role: "clerk", Login: "c@b.test", Password: "2"}}}

	out, err := ready.New(nil, nil).Leave(context.Background(), task, app, app)

	require.NoError(t, err)
	assert.True(t, out.Logins[0].OK && out.Logins[1].OK)
	assert.Equal(t, "a.demo@b.test", out.Users[0].Login)
	assert.Equal(t, "c@b.test", out.Users[1].Login)
	assert.Equal(t, []string{"admin a@b.test", "clerk c@b.test", "admin a.demo@b.test"}, app.roles)
	assert.Len(t, out.Commands, 2)
	assert.True(t, out.Commands[0].Enroll)
	assert.Empty(t, out.Tried, "nothing was guessed")
}

// CloneUser copies a user that enters, unless the login is there.
func (s *signUps) CloneUser(_ context.Context, from, to seed.UserRecord) (bool, error) {
	if s.taken == to.Login {
		return false, nil
	}
	s.users[to.Login] = s.users[from.Login]
	return true, nil
}

// HU-DAT-04: when one role enters, the others are copies of its user, with its password and their own role, and no
// sign-up is sent.
func TestDAT04_TheOthersAreCopiesOfTheOneThatEnters(t *testing.T) {
	app := &signUps{users: map[string]string{"c@b.test": "2"}, taken: "a@b.test"}
	task := ready.Task{SrcDir: t.TempDir(), App: "app", Data: app, Users: []seed.UserRecord{
		{Role: "admin", Login: "a@b.test", Password: "1"}, {Role: "clerk", Login: "c@b.test", Password: "2"}}}

	out, err := ready.New(nil, nil).Leave(context.Background(), task, app, app)

	require.NoError(t, err)
	assert.True(t, out.Logins[0].OK && out.Logins[1].OK)
	assert.Equal(t, seed.UserRecord{Role: "admin", Login: "a.demo@b.test", Password: "2"}, out.Users[0])
	assert.Equal(t, []string{"admin a.demo@b.test"}, app.roles)
	require.Len(t, out.Commands, 1)
	assert.Equal(t, "clerk", out.Commands[0].CloneOf)
}

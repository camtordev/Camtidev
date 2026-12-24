package dbclone_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
)

const mongoTemplate = "/docker-entrypoint-initdb.d/t.archive"

// scripted answers every command with the same output and keeps the arguments.
type scripted struct {
	out  string
	err  error
	args [][]string
}

func (s *scripted) Run(_ context.Context, command ...string) (string, error) {
	s.args = append(s.args, command)
	return s.out, s.err
}

func newMongo(t *testing.T, r dbclone.Runner) dbclone.Cloner {
	t.Helper()
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EngineMongo, Runner: r, Clock: &steppingClock{}, Host: "db",
		Template: mongoTemplate})
	require.NoError(t, err)
	return c
}

// CA-DAT-05.2 and CA-DAT-05.3 for MongoDB: a clone is a server of its own, whose port gives its address, and its
// method and duration are known. The name and the template go as arguments, never inside the script.
func TestDAT05_2_MongoCloneIsItsOwnServer(t *testing.T) {
	r := &scripted{out: "27103\n"}
	target, err := newMongo(t, r).Clone(context.Background(), "s_a")
	require.NoError(t, err)

	assert.Equal(t, dbclone.Target{DSN: "mongodb://db:27103", Database: "s_a", Method: dbclone.MethodOwnServer,
		Duration: 7 * time.Millisecond}, target)
	require.Len(t, r.args, 1)
	assert.Equal(t, []string{"sh", "s_a", mongoTemplate}, r.args[0][3:])
	assert.NotContains(t, r.args[0][2], "s_a")
}

// CA-DAT-05.2: a name that is not an identifier never reaches the container, and a failed command or an output without
// a port is an error, not a clone.
func TestDAT05_2_MongoRefusesBadNamesAndFailures(t *testing.T) {
	r := &scripted{out: "27103"}
	c := newMongo(t, r)
	_, err := c.Clone(context.Background(), "../a")
	require.ErrorIs(t, err, dbclone.ErrBadName)
	require.ErrorIs(t, c.Drop(context.Background(), "a b"), dbclone.ErrBadName)
	assert.Empty(t, r.args)

	_, err = newMongo(t, &scripted{out: "no port"}).Clone(context.Background(), "s_a")
	require.Error(t, err)
	down := errors.New("container down")
	failing := newMongo(t, &scripted{err: down})
	_, err = failing.Clone(context.Background(), "s_a")
	require.ErrorIs(t, err, down)
	require.ErrorIs(t, failing.Drop(context.Background(), "s_a"), down)
	require.ErrorIs(t, failing.MakeTemplate(context.Background()), down)

	_, err = dbclone.New(dbclone.Config{Engine: dbclone.EngineMongo, Runner: r, Clock: &steppingClock{}})
	require.Error(t, err, "without a template")
}

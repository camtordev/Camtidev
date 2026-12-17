package seed_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

// T-DAT-05.3 (U): the cloner of the seed picks the method of the engine of the sandbox database and runs its
// commands in the container of the database service.
func TestDAT05_3_SeedCloneMethodFollowsTheEngine(t *testing.T) {
	cases := map[string]string{sandbox.EnginePostgres: dbclone.MethodTemplateDatabase,
		sandbox.EngineMySQL: dbclone.MethodDumpRestore}
	for engine, method := range cases {
		sys := &fakeSystem{}
		c, err := seed.New(seed.Deps{}).Cloner(sys, seed.Database{Service: "db", Engine: engine}, fixedClock{}, nil)
		require.NoError(t, err)
		target, err := c.Clone(context.Background(), "sess_1")
		require.NoError(t, err, engine)
		assert.Equal(t, method, target.Method)
		require.NotEmpty(t, sys.calls)
		assert.Equal(t, "db", sys.calls[0].component)
	}
	_, err := seed.New(seed.Deps{}).Cloner(&fakeSystem{}, seed.Database{Service: "db", Engine: "sqlite"},
		fixedClock{}, nil)
	assert.Error(t, err)
}

// HU-EXP-04: the snapshot of the live database runs in the container of the database service, and only for the
// engines with a dump program.
func TestEXP04_SeedSnapshotRunsInTheDatabaseService(t *testing.T) {
	sys := &fakeSystem{}
	s, err := seed.Snapshotter(sys, seed.Database{Service: "db", Engine: sandbox.EnginePostgres})
	require.NoError(t, err)
	require.NoError(t, s.Snapshot(context.Background()))
	require.NoError(t, s.Restore(context.Background()))
	require.Len(t, sys.calls, 2)
	assert.Equal(t, "db", sys.calls[0].component)
	_, err = seed.Snapshotter(sys, seed.Database{Service: "db", Engine: "sqlite"})
	assert.Error(t, err)
}

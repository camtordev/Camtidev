//go:build acceptance

package explore_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome/chrometest"
	"github.com/camtordev/bunji/internal/seed"
)

type snapReset struct{ snap dbclone.Snapshotter }

func (r snapReset) Reset(ctx context.Context) error { return r.snap.Restore(ctx) }

// larDestroying explores F-LAR with its admin, resetting the database from the data after the seed
// around each destructive action.
func larDestroying(t *testing.T) *explore.Result {
	t.Helper()
	f := start(t, "f-lar")
	users := seedUsers(t, f, []seed.Role{{Name: "admin", Users: []seed.User{{Login: "qa-admin@f-lar.test"}}}})
	db := seed.DatabaseOf(f.plan.Recipe)
	require.NotNil(t, db)
	snap, err := seed.Snapshotter(f.sys, *db)
	require.NoError(t, err)
	ctx := longCtx(t)
	require.NoError(t, snap.Snapshot(ctx))
	session, err := chrometest.Launcher(chromeOptions()).Launch(ctx, explore.TargetOf(f.sys, f.plan.Recipe))
	require.NoError(t, err)
	defer func() { require.NoError(t, session.Close(context.Background())) }()
	res, err := explore.New(explore.Deps{Browser: session, Resetter: snapReset{snap}}).Explore(ctx,
		explore.Input{BaseURL: session.BaseURL(), AnalysisKey: f.key, Roles: users})
	require.NoError(t, err)
	return res
}

func customerCount(t *testing.T, f *started) string {
	t.Helper()
	db := seed.DatabaseOf(f.plan.Recipe)
	out, err := f.sys.Exec(longCtx(t), db.Service, nil, "mysql", "-N", "-uroot", "-p"+sandbox.DBPassword,
		sandbox.DBName, "-e", "SELECT count(*) FROM customers")
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}

// TestEXP04_1_DeleteCustomerFLar (T-EXP-04.1): deleting a customer of F-LAR runs between two resets
// of the database, and the customers are those of the template afterwards.
func TestEXP04_1_DeleteCustomerFLar(t *testing.T) {
	f := start(t, "f-lar")
	before := customerCount(t, f)
	res := larDestroying(t)
	d, ok := destructiveOf(res.Report, "Eliminar")
	require.True(t, ok)
	assert.True(t, d.Executed, d.Reason)
	require.GreaterOrEqual(t, len(res.Report.Resets), 2)
	for i, r := range res.Report.Resets {
		want := explore.ResetBefore
		if i%2 == 1 {
			want = explore.ResetAfter
		}
		assert.Equal(t, want, r.When, "reset %d", r.Seq)
	}
	assert.Equal(t, before, customerCount(t, f))
}

// TestEXP04_2_TwoExplorationsFLar (T-EXP-04.2): two explorations of F-LAR give the same canonical graph;
// the evidence index may differ.
func TestEXP04_2_TwoExplorationsFLar(t *testing.T) {
	a, err := json.Marshal(larDestroying(t).Model)
	require.NoError(t, err)
	b, err := json.Marshal(larDestroying(t).Model)
	require.NoError(t, err)
	assert.JSONEq(t, string(a), string(b))
}

//go:build integration

package execution_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/executiontest"
)

// F-LAR needs `composer install`, which cannot reach GitHub in the cloud session (BL-001); these tests run on a
// machine with normal network access.

func countRows(t *testing.T, sys *execution.System, table string) string {
	t.Helper()
	return execOut(t, sys, "php", "artisan", "tinker", "--execute=echo 'n='.DB::table('"+table+"')->count();")
}

// TestEJE07_1_QueuedJobIsProcessed covers T-EJE-07.1: the queue worker of the recipe consumes a dispatched job.
func TestEJE07_1_QueuedJobIsProcessed(t *testing.T) {
	_, _, plan, sys := startLar(t, "eje0701lar")
	require.NotEmpty(t, plan.Recipe.Processes)
	assert.Equal(t, "php artisan queue:work", plan.Recipe.Processes[0].Command)
	execOut(t, sys, "php", "artisan", "migrate", "--force")
	execOut(t, sys, "php", "artisan", "tinker", "--execute=App\\Jobs\\RecordCustomerActivity::dispatch(1, 'created');")

	require.Eventually(t, func() bool { return strings.Contains(countRows(t, sys, "activity_log"), "n=1") },
		2*time.Minute, 2*time.Second, "the worker did not process the job")
}

// TestEJE07_1_QueuedJobOfAnExistingCustomer is T-EJE-07.1 with the customer of the job in the database, whose foreign
// key rejects any other (BL-011).
func TestEJE07_1_QueuedJobOfAnExistingCustomer(t *testing.T) {
	_, _, _, sys := startLar(t, "eje0701cust")
	execOut(t, sys, "php", "artisan", "migrate", "--force")
	execOut(t, sys, "php", "artisan", "db:seed", "--force")
	execOut(t, sys, "php", "artisan", "tinker", "--execute=App\\Jobs\\RecordCustomerActivity::dispatch(1, 'created');")

	require.Eventually(t, func() bool { return strings.Contains(countRows(t, sys, "activity_log"), "n=1") },
		2*time.Minute, 2*time.Second, "the worker did not process the job")
}

// TestEJE07_2_SchedulerRunsOnTheTick covers T-EJE-07.2: advancing the controllable clock one minute makes Bunji run
// schedule:run, and the every-minute task leaves its row.
func TestEJE07_2_SchedulerRunsOnTheTick(t *testing.T) {
	clock := executiontest.NewTickClock(time.Now())
	eng := execution.New(execution.Deps{Patcher: executiontest.SessionPatcher(), TickClock: clock,
		Logger: slog.New(slog.NewTextHandler(testWriter{t}, nil))})
	p := project(t, executiontest.Fixture(t, "f-lar"), "eje0702lar")
	_, sys := run(t, eng, p)
	execOut(t, sys, "php", "artisan", "migrate", "--force")
	assert.Contains(t, countRows(t, sys, "scheduled_ticks"), "n=0")

	require.Eventually(t, func() bool { return clock.Pending() == 1 }, 10*time.Second, 50*time.Millisecond)
	clock.Advance(time.Minute)

	require.Eventually(t, func() bool { return strings.Contains(countRows(t, sys, "scheduled_ticks"), "n=1") },
		time.Minute, 2*time.Second, "schedule:run left no row")
}

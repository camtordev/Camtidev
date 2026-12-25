package cli

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// CA-DAT-02.3, D-24: the seeder that failed is an item for the dev when the run went on without it, without the end of
// its command, that may have a password.
func TestDAT02_3_FailedSeederIsPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	items, err := failedSeeder(path)
	require.NoError(t, err, "a run without that stage has no report")
	assert.Empty(t, items)

	rep := seed.Report{Commands: []seed.CommandRun{{Command: "migrate", OK: true},
		{Command: "php artisan tinker --execute=\"create('a', 'hidden-word')\"", Error: "no column named x"}}}
	require.NoError(t, writeFile(path, rep))
	items, err = failedSeeder(path)
	require.NoError(t, err)
	assert.Empty(t, items, "the run did not go on")

	rep.Continued = true
	require.NoError(t, writeFile(path, rep))
	items, err = failedSeeder(path)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "seeder_failed", items[0].Kind)
	assert.NotContains(t, items[0].Subject, "hidden-word")
	assert.Contains(t, items[0].Detail, "no column named x")
}

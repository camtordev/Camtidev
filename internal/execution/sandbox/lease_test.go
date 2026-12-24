package sandbox

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EJE-09.3: the sandbox of another process that is alive is not a leftover; the one of a dead process, of this one
// or of nobody is.
func TestEJE09_3_Leases(t *testing.T) {
	l := Leases{Dir: filepath.Join(t.TempDir(), "runs")}
	write := func(run, owner string) {
		require.NoError(t, os.WriteFile(filepath.Join(l.Dir, run), []byte(owner), 0o600))
	}

	require.NoError(t, l.Hold("mine"))
	write("other", strconv.Itoa(os.Getppid()))
	write("dead", "2147483646")
	write("broken", "x")

	assert.True(t, l.HeldByOther("other"))
	for _, run := range []string{"mine", "dead", "broken", "unknown"} {
		assert.False(t, l.HeldByOther(run), run)
	}
	l.Release("other")
	assert.False(t, l.HeldByOther("other"))
}

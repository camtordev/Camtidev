package sandbox_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-09: two runs at the same time may get the same closed network; the second one takes the next addresses instead
// of asking the dev (E-Shop-Using-PHP beside three more projects).
func TestEJE09_NetworkThatAnotherRunHas(t *testing.T) {
	work := t.TempDir()
	stop := errors.New("no port")
	ups, seen := 0, []string{}
	cmd := &executiontest.Commander{Respond: func(c sandbox.Cmd) (string, error) {
		switch {
		case slices.Contains(c.Args, "up"):
			data, err := os.ReadFile(filepath.Join(work, "compose.yml"))
			require.NoError(t, err)
			seen = append(seen, string(data))
			if ups++; ups < 3 {
				return "", errors.New("invalid pool request: Pool overlaps with other one on this address space")
			}
		case slices.Contains(c.Args, "port"):
			return "", stop
		}
		return "", nil
	}}
	s := sandbox.New(sandbox.Options{Commander: cmd, Isolation: &sandbox.Isolation{
		Simulators: &sandbox.SimulatorsService{Image: "bunji/sim@sha256:x"}}})

	_, err := s.Up(context.Background(), sandbox.Target{Project: "bunji-shift", SrcDir: t.TempDir(), WorkDir: work},
		railpackRecipe())

	require.ErrorIs(t, err, stop, "the third network was free")
	require.Len(t, seen, 3)
	for i, text := range seen {
		assert.Contains(t, text, "ipv4_address: "+sandbox.SimulatorsAddress("bunji-shift", i))
	}
	assert.NotEqual(t, sandbox.SimulatorsAddress("bunji-shift", 0), sandbox.SimulatorsAddress("bunji-shift", 2))
}

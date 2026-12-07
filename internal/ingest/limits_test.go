package ingest_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/ingest/ingesttest"
)

const mb = 1 << 20

// TestING04_2_RepoOverTheLimitStops covers T-ING-04.2 (CA-ING-04.2): with a limit of 1 MB and a repository of
// 5 MB the ingest stops before copying anything and the error carries both sizes, for a commit and for the
// current state.
func TestING04_2_RepoOverTheLimitStops(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("big.bin", strings.Repeat("x", 5*mb))
	r.Write("small.txt", "hi\n")
	r.Commit("initial")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)

	for name, ref := range map[string]string{"commit": "HEAD", "current state": ""} {
		t.Run(name, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "src")

			_, err := ing.Materialize(t.Context(), ingest.Source{Path: r.Dir, Ref: ref, MaxBytes: 1 * mb}, dst)

			require.ErrorIs(t, err, ingest.ErrTooLarge)
			var size *ingest.SizeError
			require.True(t, errors.As(err, &size))
			assert.Equal(t, int64(1*mb), size.Limit)
			assert.GreaterOrEqual(t, size.Size, int64(5*mb))
			entries, _ := os.ReadDir(dst)
			assert.Empty(t, entries, "nothing was copied")
		})
	}
}

// TestING04_2_RepoUnderTheLimitIsCopied: the limit does not stop a repository that fits, and 0 means no limit.
func TestING04_2_RepoUnderTheLimitIsCopied(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("a.txt", strings.Repeat("x", 2*mb))
	r.Commit("initial")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test"})
	require.NoError(t, err)

	for _, limit := range []int64{0, 10 * mb} {
		dst := filepath.Join(t.TempDir(), "src")
		_, err := ing.Materialize(t.Context(), ingest.Source{Path: r.Dir, Ref: "HEAD", MaxBytes: limit}, dst)
		require.NoError(t, err, "limit %d", limit)
		assert.FileExists(t, filepath.Join(dst, "a.txt"))
	}
}

// TestING04_1_SuccessfulIngestLeavesNoScratch covers the successful half of T-ING-04.1 (CA-ING-04.1): after the
// copy there is no scratch directory left, and the copy is in place.
func TestING04_1_SuccessfulIngestLeavesNoScratch(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("a.txt", "hello\n")
	r.Commit("initial")
	scratch := filepath.Join(t.TempDir(), "tmp")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test", ScratchRoot: scratch})
	require.NoError(t, err)
	dst := filepath.Join(t.TempDir(), "src")

	_, err = ing.Materialize(t.Context(), ingest.Source{Path: r.Dir, Ref: "HEAD"}, dst)

	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(dst, "a.txt"))
	entries, err := os.ReadDir(scratch)
	require.NoError(t, err)
	assert.Empty(t, entries, "no scratch directory remains")
}

// TestING04_1_FailedIngestLeavesNoScratch: an error in the middle of the ingest also cleans up.
func TestING04_1_FailedIngestLeavesNoScratch(t *testing.T) {
	r := ingesttest.NewRepo(t)
	r.Write("a.txt", "hello\n")
	r.Commit("initial")
	scratch := filepath.Join(t.TempDir(), "tmp")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test", ScratchRoot: scratch})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = ing.Materialize(ctx, ingest.Source{Path: r.Dir, Ref: "HEAD"}, filepath.Join(t.TempDir(), "src"))

	require.Error(t, err)
	entries, _ := os.ReadDir(scratch)
	assert.Empty(t, entries)
}

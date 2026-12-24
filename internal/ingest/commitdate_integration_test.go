//go:build integration

package ingest_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
)

// HU-ING-03: the identity says when the project last changed, for the versions of its packages. Adding the folder of
// Bunji or editing a text years later does not count, and neither changes how the key is made.
func TestING03_DateOfTheLastChange(t *testing.T) {
	ingesttest.Isolate(t)
	r := ingesttest.NewRepo(t)
	at := func(date, file string) string {
		t.Setenv("GIT_COMMITTER_DATE", date)
		r.Write(file, "x\n")
		return r.Commit(file)
	}
	at("2019-03-14T10:00:00Z", "app.py")
	at("2024-01-01T10:00:00Z", "docs/guide.md")
	sha := at("2026-01-01T10:00:00Z", ".bunji/config.yml")

	id, err := newIngestor(t).Identify(context.Background(), ingest.Source{Path: r.Dir, Ref: sha})
	require.NoError(t, err)
	assert.Equal(t, "2019-03-14T10:00:00", id.CommitDate[:19])

	url := ingesttest.NewGitServer(t, nil).AddRepo(t, "app", r)
	remote, _, err := remoteIngest(t, ingest.Source{URL: url, Ref: sha})
	require.NoError(t, err)
	assert.NotEmpty(t, remote.CommitDate)

	source := filepath.Join(t.TempDir(), "source.json")
	data, err := json.Marshal(id)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(source, data, 0o600))
	assert.Equal(t, "2019-03-14", ingest.ReadCommitDate(source).Format(time.DateOnly))
	assert.True(t, ingest.ReadCommitDate(source+".none").IsZero())
}

package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/review"
)

type fakeReview struct{ in cli.ReviewInput }

func (f fakeReview) Review(context.Context) (cli.ReviewInput, error) { return f.in, nil }

func reviewHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	m := modeltest.FLAR(t)
	h.deps.Review = fakeReview{in: cli.ReviewInput{Model: m,
		Extra: []review.Item{review.NewItem(review.KindScreenUnreachable, "GET /reports", "")}}}
	return h, modeltest.ScreenID(t, m, "/users")
}

// T-REV-05.1 through the command: three decisions are written only with --write, and the file is valid.
func TestREV05_ReviewCommandWritesOnlyWithWrite(t *testing.T) {
	h, users := reviewHarness(t)
	dir := t.TempDir()
	args := []string{"review", dir, "--hide", users, "--message", users + "=en revisión",
		"--accept", "screen_unreachable:GET /reports"}
	require.Equal(t, cli.ExitOK, h.run(args...), h.stderr.String())
	assert.Contains(t, h.stdout.String(), "--write")
	assert.NoFileExists(t, review.Path(dir))

	require.Equal(t, cli.ExitOK, h.run(append(args, "--write")...), h.stderr.String())
	d, err := review.Load(review.Path(dir))
	require.NoError(t, err)
	assert.Equal(t, "hidden", string(d.Screens[users].Visibility))
	assert.Equal(t, "en revisión", d.Screens[users].Message)
	assert.Equal(t, []string{"screen_unreachable:GET /reports"}, d.Accepted)
}

// T-REV-03.1 through the command: --json lists every pending item with its decided flag.
func TestREV03_ReviewCommandListsPending(t *testing.T) {
	h, _ := reviewHarness(t)
	dir := t.TempDir()
	require.Equal(t, cli.ExitOK, h.run("review", dir, "--json"), h.stderr.String())
	var res struct {
		Written   bool          `json:"written"`
		Pending   []review.Item `json:"pending"`
		Undecided int           `json:"undecided"`
	}
	require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &res))
	assert.False(t, res.Written)
	require.NotEmpty(t, res.Pending)
	assert.Equal(t, len(res.Pending), res.Undecided)

	require.Equal(t, cli.ExitOK, h.run("review", dir, "--accept", "screen_unreachable:GET /reports",
		"--json"), h.stderr.String())
	require.NoError(t, json.Unmarshal(h.stdout.Bytes(), &res))
	assert.Equal(t, len(res.Pending)-1, res.Undecided)
}

func TestReviewCommandRejectsInvalidFile(t *testing.T) {
	h, _ := reviewHarness(t)
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".bunji"), 0o750))
	require.NoError(t, os.WriteFile(review.Path(dir), []byte("version: 1\nscreens:\n  scr_x: {visibility: nope}\n"),
		0o600))
	assert.NotEqual(t, cli.ExitOK, h.run("review", dir))
	assert.Contains(t, h.stderr.String(), "3")
}

func TestReviewCommandRejectsBadFlag(t *testing.T) {
	h, users := reviewHarness(t)
	assert.Equal(t, cli.ExitUsage, h.run("review", t.TempDir(), "--status", users+"=invisible"))
	assert.Equal(t, cli.ExitUsage, h.run("review", t.TempDir(), "--text", "abc=texto"))
}

func TestReviewCommandWithoutRun(t *testing.T) {
	h := newHarness(t)
	assert.Equal(t, cli.ExitUsage, h.run("review"))
	assert.Contains(t, h.stderr.String(), "ninguna ejecución")
}

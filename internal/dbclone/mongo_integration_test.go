//go:build integration

package dbclone_test

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
)

const imgMongo = "mongo:5.0@sha256:41108d183e972dcbf98d09ed83f6cfc89a471a3f15d06f9d64a95e45d9db8dd2"

// T-DAT-05.2 on MongoDB: clones made at once have every database of the template with its name and its indexes; what
// one writes is in neither the other nor the original; and dropping one, even twice, leaves nothing of it.
func TestDAT05_2_MongoClones(t *testing.T) {
	r := startDB(t, imgMongo)
	// With its volumes, which are of 300 MB.
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", r.id).Run() })
	ctx := context.Background()
	eval := func(address, js string) string {
		out, err := r.Run(ctx, "mongosh", "--quiet", address, "--eval", js)
		require.NoError(t, err, out)
		return strings.TrimSpace(out)
	}
	const original = "mongodb://127.0.0.1:27017"
	waitFor(t, r, "mongosh", "--quiet", original, "--eval", "1")
	eval(original, `db.getSiblingDB("shop").notes.insertOne({text: "x"});
		db.getSiblingDB("app").users.createIndex({email: 1}, {unique: true})`)
	_, err := r.Run(ctx, "sh", "-c", "mongodump --quiet --archive=/tmp/t.archive")
	require.NoError(t, err)
	c, err := dbclone.New(dbclone.Config{Engine: dbclone.EngineMongo, Runner: r, Clock: realClock{}, Host: "127.0.0.1",
		Template: "/tmp/t.archive"})
	require.NoError(t, err)
	require.NoError(t, c.MakeTemplate(ctx))

	targets := make([]dbclone.Target, 3)
	errs := make([]error, 3)
	var wg sync.WaitGroup
	for i := range targets {
		wg.Go(func() { targets[i], errs[i] = c.Clone(ctx, fmt.Sprintf("s_ag%d", i+1)) })
	}
	wg.Wait()
	for i := range targets {
		require.NoError(t, errs[i])
		t.Logf("clone %s in %v", targets[i].DSN, targets[i].Duration)
	}
	const count = `db.getSiblingDB("shop").notes.countDocuments()`
	eval(targets[0].DSN, `db.getSiblingDB("shop").notes.insertOne({text: "only in the first"})`)
	assert.Equal(t, "2", eval(targets[0].DSN, count))
	assert.Equal(t, "1", eval(targets[1].DSN, count))
	assert.Equal(t, "1", eval(original, count))
	assert.Equal(t, "2", eval(targets[1].DSN, `db.getSiblingDB("app").users.getIndexes().length`))
	memory, _ := r.Run(ctx, "sh", "-c", "ps -o rss=,args= -C mongod; du -sh /data/bunji-sessions/*")
	t.Log(memory)

	require.NoError(t, c.Drop(ctx, "s_ag1"))
	require.NoError(t, c.Drop(ctx, "s_ag1"))
	left, err := r.Run(ctx, "sh", "-c", "ls /data/bunji-sessions; pgrep -af dbpath")
	require.NoError(t, err)
	assert.NotContains(t, left, "s_ag1")
	assert.Equal(t, 2, strings.Count(left, "--dbpath"), left)
	assert.Equal(t, 2, strings.Count(left, "port-"), left)
	assert.Equal(t, "1", eval(targets[1].DSN, count), "the other clones stay up")
}

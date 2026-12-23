//go:build integration

package synth_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// prismaSchema declares its unique columns the way Prisma does: a plain column plus CREATE UNIQUE INDEX, not a
// UNIQUE constraint. One unique index spans two columns.
const prismaSchema = `
CREATE TABLE "Tag" (id serial PRIMARY KEY, name text NOT NULL);
CREATE UNIQUE INDEX "Tag_name_key" ON "Tag"(name);
CREATE TABLE "Follow" (id serial PRIMARY KEY, a int NOT NULL, b int NOT NULL);
CREATE UNIQUE INDEX "Follow_a_b_key" ON "Follow"(a, b);`

// T-DAT-03.1 with unique indexes: a column made unique by an index, as in the realworld app on Prisma, gets distinct
// values even from a generator with few values (sixty first names);
// before, only UNIQUE constraints were read and the insert failed on a repeated name.
func TestDAT03_UniqueIndexesHoldOnPostgres(t *testing.T) {
	db := startPostgres(t)
	ctx := context.Background()
	_, err := db.Query(ctx, prismaSchema)
	require.NoError(t, err)

	_, err = synth.Run(ctx, synth.Config{Engine: synth.EnginePostgres, Database: "app", Runner: db, Seed: 1,
		Rows: 60, Mapping: map[string]string{"Tag.name": "first_name"}})

	require.NoError(t, err)
	dup, err := db.Query(ctx, `SELECT count(*) - count(DISTINCT name) FROM "Tag"`)
	require.NoError(t, err)
	assert.Equal(t, "0", strings.TrimSpace(dup))
	pairs, err := db.Query(ctx, `SELECT count(*) - count(DISTINCT (a, b)) FROM "Follow"`)
	require.NoError(t, err)
	assert.Equal(t, "0", strings.TrimSpace(pairs))
}

func startPostgres(t *testing.T) pg {
	t.Helper()
	out, err := exec.Command("docker", "run", "-d", "--rm", "--label", "bunji.run=test-synth", "-e", "POSTGRES_DB=app",
		"-e", "POSTGRES_USER=sandbox", "-e", "POSTGRES_PASSWORD=sandbox", imgPostgres).CombinedOutput()
	require.NoError(t, err, string(out))
	db := pg{id: strings.TrimSpace(string(out))}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", db.id).Run() })
	for i := 0; ; i++ {
		if _, err := db.Query(context.Background(), "SELECT 1"); err == nil {
			return db
		}
		require.Less(t, i, 120, "database did not start")
		time.Sleep(time.Second)
	}
}

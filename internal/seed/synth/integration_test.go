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

const imgPostgres = "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b"

type pg struct{ id string }

func (p pg) Query(ctx context.Context, sql string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", "exec", p.id, "psql", "-U", "sandbox", "-d", "app", "-At", "-F",
		"\t", "-v", "ON_ERROR_STOP=1", "-c", sql).CombinedOutput()
	if err != nil {
		return string(out), err
	}
	return string(out), nil
}

// fnosSchema is fixture F-NOS: no seeders; foreign keys, a unique column and check constraints.
const fnosSchema = `
CREATE TABLE customers (id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE, name varchar(80) NOT NULL,
  status varchar(10) NOT NULL CHECK (status IN ('active','inactive')));
CREATE TABLE orders (id serial PRIMARY KEY, customer_id int NOT NULL REFERENCES customers(id),
  total numeric(10,2) NOT NULL CHECK (total >= 0), placed_at timestamp NOT NULL);
CREATE TABLE order_notes (id serial PRIMARY KEY, order_id int NOT NULL REFERENCES orders(id), note text NOT NULL);`

// T-DAT-03.1 and T-DAT-03.5 against a real PostgreSQL: the generated rows are accepted by every constraint of the
// database (it would reject the INSERT otherwise) and each table gets the rows asked for.
func TestDAT03_RealPostgresAcceptsTheGeneratedData(t *testing.T) {
	out, err := exec.Command("docker", "run", "-d", "--rm", "--label", "bunji.run=test-synth", "-e", "POSTGRES_DB=app",
		"-e", "POSTGRES_USER=sandbox", "-e", "POSTGRES_PASSWORD=sandbox", imgPostgres).CombinedOutput()
	require.NoError(t, err, string(out))
	db := pg{id: strings.TrimSpace(string(out))}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", db.id).Run() })
	ctx := context.Background()
	for i := 0; ; i++ {
		if _, err := db.Query(ctx, "SELECT 1"); err == nil {
			break
		}
		require.Less(t, i, 120, "database did not start")
		time.Sleep(time.Second)
	}
	_, err = db.Query(ctx, fnosSchema)
	require.NoError(t, err)

	rep, err := synth.Run(ctx, synth.Config{Engine: synth.EnginePostgres, Database: "app", Runner: db, Seed: 1,
		Rows: 25})

	require.NoError(t, err)
	for _, tb := range rep.Tables {
		assert.Equal(t, 25, tb.Rows, tb.Name)
		n, err := db.Query(ctx, "SELECT count(*) FROM "+tb.Name)
		require.NoError(t, err)
		assert.Equal(t, "25", strings.TrimSpace(n), tb.Name)
	}
	orphans, err := db.Query(ctx, "SELECT count(*) FROM orders o LEFT JOIN customers c ON c.id=o.customer_id "+
		"WHERE c.id IS NULL")
	require.NoError(t, err)
	assert.Equal(t, "0", strings.TrimSpace(orphans))
	// The serial moved past the explicit ids: the application can keep inserting.
	_, err = db.Query(ctx, "INSERT INTO customers (email, name, status) VALUES ('x@y.test', 'x', 'active')")
	assert.NoError(t, err)
}

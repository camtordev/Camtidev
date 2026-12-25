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

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1 on real databases: a column whose type has a form of its own gets a value that it takes; one refused left
// the whole table empty (cptyres-system).
func TestDAT03_1_TypesOfRealDatabases(t *testing.T) {
	for engine, db := range map[string]struct {
		cmd    []string
		create string
	}{
		sandbox.EnginePostgres: {[]string{"psql", "-U", "sandbox", "-d", "app", "-At", "-F", "\t", "-c"},
			"CREATE TABLE kinds (id serial PRIMARY KEY, opens time NOT NULL, closes timetz NOT NULL, " +
				"lasts interval NOT NULL, host inet NOT NULL, net cidr NOT NULL, card macaddr NOT NULL, " +
				"place point NOT NULL, doc xml NOT NULL, ages int4range NOT NULL, fee money NOT NULL, " +
				"model_year integer NOT NULL, data bytea NOT NULL, name text NOT NULL)"},
		sandbox.EngineMySQL: {[]string{"mysql", "-N", "-B", "-usandbox", "-psandbox", "-h127.0.0.1", "app", "-e"},
			"CREATE TABLE kinds (id int AUTO_INCREMENT PRIMARY KEY, year year NOT NULL, opens time NOT NULL, " +
				"data blob NOT NULL, bits binary(4) NOT NULL, size set('s','m') NOT NULL, name text NOT NULL)"},
	} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			service, ok := sandbox.DatabaseService(engine)
			require.True(t, ok)
			args := []string{"run", "-d", "--rm", "--label", "bunji.run=test-synth"}
			for k, v := range service.Env {
				args = append(args, "-e", k+"="+v)
			}
			out, err := exec.Command("docker", append(args, service.Image)...).Output()
			require.NoError(t, err)
			c := client{id: strings.TrimSpace(string(out)), cmd: db.cmd}
			t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", c.id).Run() })
			ctx := context.Background()
			require.Eventually(t, func() bool { _, err := c.Query(ctx, "SELECT 1"); return err == nil },
				90*time.Second, time.Second)
			_, err = c.Query(ctx, db.create)
			require.NoError(t, err)

			rep, err := synth.Run(ctx, synth.Config{Engine: engine, Database: "app", Runner: c, Seed: 4, Lang: "es",
				Rows: 30})

			require.NoError(t, err)
			assert.Empty(t, rep.Warnings)
			require.Len(t, rep.Tables, 1)
			assert.Equal(t, 30, rep.Tables[0].Rows)
		})
	}
}

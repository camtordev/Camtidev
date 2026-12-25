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

const enumUsers = "(id int PRIMARY KEY, email varchar(200) NOT NULL, password varchar(60) NOT NULL, role "

// CA-DAT-03.1 and CA-DAT-04.1 on real databases: the ENUM of MySQL and the types of PostgreSQL are filled with their
// own values, and a test user gets the one of its role.
func TestDAT03_1_NativeEnumsOfRealDatabases(t *testing.T) {
	for engine, c := range map[string]struct{ cmd, setup []string }{
		sandbox.EnginePostgres: {[]string{"psql", "-U", "sandbox", "-d", "app", "-At", "-F", "\t", "-c"},
			[]string{"CREATE TYPE kind AS ENUM ('ADMIN', 'it''s')",
				"CREATE TABLE users " + enumUsers + "kind NOT NULL)"}},
		sandbox.EngineMySQL: {[]string{"mysql", "-N", "-B", "-usandbox", "-psandbox", "-h127.0.0.1", "app", "-e"},
			[]string{"CREATE TABLE users " + enumUsers + "ENUM('ADMIN', 'it''s') NOT NULL)"}},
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
			db := client{id: strings.TrimSpace(string(out)), cmd: c.cmd}
			t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", db.id).Run() })
			ctx := context.Background()
			require.Eventually(t, func() bool { _, err := db.Query(ctx, "SELECT 1"); return err == nil },
				90*time.Second, time.Second)
			for _, sql := range c.setup {
				_, err = db.Query(ctx, sql)
				require.NoError(t, err)
			}
			cfg := synth.Config{Engine: engine, Database: "app", Runner: db, Seed: 4, Rows: 20}

			rep, err := synth.Run(ctx, cfg)
			require.NoError(t, err)
			assert.Empty(t, rep.Warnings)
			user := synth.User{Login: "a@b.c", Password: "x", Role: "admin"}
			table, err := synth.TakeUser(ctx, cfg, rep.Tables, user, 0)
			require.NoError(t, err)

			assert.Equal(t, "users", table)
			role, err := db.Query(ctx, "SELECT role FROM users WHERE email='a@b.c'")
			require.NoError(t, err)
			assert.Equal(t, "ADMIN", strings.TrimSpace(role))
		})
	}
}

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

// CA-DAT-04.1 on real databases: the roles of config.yml are in their table, and a test user has only its own in the
// table between both, whether it was there or not.
func TestDAT04_1_RolesOfRealDatabases(t *testing.T) {
	for engine, c := range map[string]struct{ cmd []string }{
		sandbox.EnginePostgres: {[]string{"psql", "-U", "sandbox", "-d", "app", "-At", "-F", "\t", "-c"}},
		sandbox.EngineMySQL:    {[]string{"mysql", "-N", "-B", "-usandbox", "-psandbox", "-h127.0.0.1", "app", "-e"}},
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
			for _, sql := range []string{
				"CREATE TABLE roles (id int PRIMARY KEY, name varchar(20) NOT NULL UNIQUE)",
				"CREATE TABLE users (id int PRIMARY KEY, email varchar(200) NOT NULL, password varchar(60) NOT NULL)",
				"CREATE TABLE model_has_roles (role_id int NOT NULL, model_type varchar(80) NOT NULL, " +
					"model_id int NOT NULL, PRIMARY KEY (role_id, model_id, model_type), " +
					"FOREIGN KEY (role_id) REFERENCES roles(id))",
				"CREATE TABLE role_user (user_id int NOT NULL, role_id int NOT NULL, PRIMARY KEY (user_id, role_id), " +
					"FOREIGN KEY (user_id) REFERENCES users(id), FOREIGN KEY (role_id) REFERENCES roles(id))",
			} {
				_, err = db.Query(ctx, sql)
				require.NoError(t, err)
			}
			cfg := synth.Config{Engine: engine, Database: "app", Runner: db, Seed: 4, Rows: 9,
				Roles: []string{"admin", "editor"}}
			rep, err := synth.Run(ctx, cfg)
			require.NoError(t, err)
			_, err = db.Query(ctx, "INSERT INTO users VALUES (99, 'new@b.c', 'x')")
			require.NoError(t, err)
			_, err = db.Query(ctx, "UPDATE users SET email='old@b.c' WHERE id=1")
			require.NoError(t, err)

			for _, login := range []string{"old@b.c", "new@b.c"} {
				require.NoError(t, synth.GiveRole(ctx, cfg, rep.Tables, synth.User{Login: login, Role: "editor",
					Model: `App\Models\User`}))
			}

			for _, sql := range []string{"SELECT user_id, role_id FROM role_user WHERE user_id IN (1, 99) ORDER BY 1",
				"SELECT model_id, role_id FROM model_has_roles WHERE model_id=99"} {
				out, err := db.Query(ctx, sql)
				require.NoError(t, err)
				want := "1\t2\n99\t2"
				if strings.Contains(sql, "model_id") {
					want = "99\t2"
				}
				assert.Equal(t, want, strings.TrimSpace(out), sql)
			}
		})
	}
}

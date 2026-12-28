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

// realDatabase is a container of an engine; quoted writes ' as its quote of identifiers and INSTANT as its type.
type realDatabase struct {
	client
	quoted func(sql string) string
}

func startDatabase(t *testing.T, engine string) realDatabase {
	t.Helper()
	cmd, quote, instant := []string{"psql", "-U", "sandbox", "-d", "app", "-At", "-F", "\t", "-c"}, `"`, "timestamp"
	if engine == sandbox.EngineMySQL {
		cmd = []string{"mysql", "-N", "-B", "-usandbox", "-psandbox", "-h127.0.0.1", "app", "-e"}
		quote, instant = "`", "timestamp(3)"
	}
	service, ok := sandbox.DatabaseService(engine)
	require.True(t, ok)
	args := []string{"run", "-d", "--rm", "--label", "bunji.run=test-synth"}
	for k, v := range service.Env {
		args = append(args, "-e", k+"="+v)
	}
	out, err := exec.Command("docker", append(args, service.Image)...).Output()
	require.NoError(t, err)
	db := client{id: strings.TrimSpace(string(out)), cmd: cmd}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", db.id).Run() })
	require.Eventually(t, func() bool { _, err := db.Query(context.Background(), "SELECT 1"); return err == nil },
		90*time.Second, time.Second)
	return realDatabase{client: db, quoted: strings.NewReplacer("'", quote, "INSTANT", instant).Replace}
}

// filledWith creates the tables and fills them.
func (db realDatabase) filledWith(t *testing.T, engine string, tables ...string) (synth.Config, []synth.TableReport) {
	t.Helper()
	for _, sql := range tables {
		_, err := db.Query(context.Background(), db.quoted(sql))
		require.NoError(t, err, sql)
	}
	cfg := synth.Config{Engine: engine, Database: "app", Runner: db, Seed: 4, Rows: 6}
	rep, err := synth.Run(context.Background(), cfg)
	require.NoError(t, err)
	return cfg, rep.Tables
}

// CA-DAT-04.1 (E-109): the account of better-auth on real databases, whose keys have only 36 characters.
func TestDAT04_1_BetterAuthOfRealDatabases(t *testing.T) {
	for _, engine := range []string{sandbox.EnginePostgres, sandbox.EngineMySQL} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			db, ctx := startDatabase(t, engine), context.Background()
			cfg, tables := db.filledWith(t, engine,
				"CREATE TABLE 'user' (id varchar(36) PRIMARY KEY, name varchar(255) NOT NULL, "+
					"email varchar(255) NOT NULL UNIQUE, 'emailVerified' boolean NOT NULL, image text, "+
					"'createdAt' INSTANT NOT NULL, 'updatedAt' INSTANT NOT NULL)",
				"CREATE TABLE account (id varchar(36) PRIMARY KEY, 'accountId' text NOT NULL, "+
					"'providerId' text NOT NULL, 'userId' varchar(36) NOT NULL, 'accessToken' text, password text, "+
					"'createdAt' INSTANT NOT NULL, 'updatedAt' INSTANT NOT NULL, "+
					"FOREIGN KEY ('userId') REFERENCES 'user'(id) ON DELETE CASCADE)")

			for range 2 {
				table, err := synth.TakeUser(ctx, cfg, tables, synth.User{Login: "a@b.c", Password: "salt:key",
					Role: "admin"}, 1)
				require.NoError(t, err)
				assert.Equal(t, "user", table)
			}

			got, err := db.Query(ctx, db.quoted("SELECT a.'providerId', a.password, count(*) FROM account a "+
				"JOIN 'user' u ON u.id = a.'userId' AND "+
				"u.id = a.'accountId' WHERE u.'emailVerified' AND u.email = ")+"'a@b.c'"+
				" GROUP BY 1, 2")
			require.NoError(t, err)
			assert.Equal(t, "credential\tsalt:key\t1", strings.TrimSpace(got))
		})
	}
}

// CA-DAT-04.1 (E-109): the authorities of Spring Security on real databases.
func TestDAT04_1_AuthoritiesOfRealDatabases(t *testing.T) {
	for _, engine := range []string{sandbox.EnginePostgres, sandbox.EngineMySQL} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			db, ctx := startDatabase(t, engine), context.Background()
			cfg, tables := db.filledWith(t, engine,
				"CREATE TABLE users (username varchar(50) PRIMARY KEY, password varchar(100) NOT NULL, "+
					"enabled boolean NOT NULL)",
				"CREATE TABLE authorities (username varchar(50) NOT NULL, authority varchar(50) NOT NULL, "+
					"UNIQUE (username, authority), FOREIGN KEY (username) REFERENCES users(username))")
			u := synth.User{Login: "ana", Password: "x", Role: "admin"}

			_, err := synth.TakeUser(ctx, cfg, tables, u, 1)
			require.NoError(t, err)
			require.NoError(t, synth.GiveRole(ctx, cfg, tables, u))

			got, err := db.Query(ctx, "SELECT authority FROM authorities WHERE username = 'ana'")
			require.NoError(t, err)
			assert.Equal(t, "ROLE_ADMIN", strings.TrimSpace(got))
		})
	}
}

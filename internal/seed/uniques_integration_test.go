//go:build integration

package seed

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// container is a System with only a database.
type container struct {
	System
	id string
}

func (c container) Exec(ctx context.Context, _ string, env map[string]string, cmd ...string) (string, error) {
	args := []string{"exec"}
	for k, v := range env {
		args = append(args, "-e", k+"="+v)
	}
	out, err := exec.CommandContext(ctx, "docker", append(append(args, c.id), cmd...)...).Output()
	return string(out), err
}

// The unique indexes of several columns are read from the real databases: in their order, without the primary keys,
// the ones of one column nor, in PostgreSQL, the ones with a condition.
func TestDAT03_UniqueIndexesOfRealDatabases(t *testing.T) {
	for _, engine := range []string{sandbox.EnginePostgres, sandbox.EngineMySQL} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			service, ok := sandbox.DatabaseService(engine)
			require.True(t, ok)
			args := []string{"run", "-d", "--rm", "--label", "bunji.run=test-seed"}
			for k, v := range service.Env {
				args = append(args, "-e", k+"="+v)
			}
			out, err := exec.Command("docker", append(args, service.Image)...).Output()
			require.NoError(t, err)
			sys := container{id: strings.TrimSpace(string(out))}
			t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", sys.id).Run() })
			db := Database{Service: sandbox.DBService, Engine: engine}
			ctx := context.Background()
			query := func(sql string) error {
				cmd, env := db.client(sql)
				_, err := sys.Exec(ctx, db.Service, env, cmd...)
				return err
			}
			require.Eventually(t, func() bool { return query("SELECT 1") == nil }, 90*time.Second, time.Second)
			sqls := []string{
				"CREATE TABLE tags (id int PRIMARY KEY, name varchar(40), user_id int, slug varchar(40) UNIQUE)",
				"CREATE UNIQUE INDEX tags_user_name ON tags (user_id, name)",
				"CREATE TABLE seats (row_id int, user_id int, PRIMARY KEY (row_id, user_id))"}
			if engine == sandbox.EnginePostgres {
				sqls = append(sqls, "CREATE UNIQUE INDEX partial ON tags (user_id, slug) WHERE slug <> ''")
			}
			for _, sql := range sqls {
				require.NoError(t, query(sql), sql)
			}

			s, err := introspect(ctx, sys, db)

			require.NoError(t, err)
			got := map[string][][]string{}
			for _, tb := range s.Tables {
				got[tb.Name] = tb.Uniques
			}
			assert.Equal(t, map[string][][]string{"tags": {{"user_id", "name"}}, "seats": nil}, got)
		})
	}
}

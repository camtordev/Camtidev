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

// client runs SQL with the client of a database container.
type client struct {
	id  string
	cmd []string
}

func (c client) Query(ctx context.Context, sql string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", append(append([]string{"exec", c.id}, c.cmd...), sql)...).Output()
	return string(out), err
}

// CA-DAT-03.1 on real databases: short keys, decimals of few digits and accents fit their columns.
func TestDAT03_1_LimitsOfRealDatabases(t *testing.T) {
	for engine, cmd := range map[string][]string{
		sandbox.EnginePostgres: {"psql", "-U", "sandbox", "-d", "app", "-At", "-F", "\t", "-c"},
		sandbox.EngineMySQL:    {"mysql", "-N", "-B", "-usandbox", "-psandbox", "-h127.0.0.1", "app", "-e"},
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
			db := client{id: strings.TrimSpace(string(out)), cmd: cmd}
			t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", "-v", db.id).Run() })
			ctx := context.Background()
			require.Eventually(t, func() bool { _, err := db.Query(ctx, "SELECT 1"); return err == nil },
				90*time.Second, time.Second)
			_, err = db.Query(ctx, "CREATE TABLE area (code varchar(2) PRIMARY KEY, title varchar(7) NOT NULL, "+
				"delay decimal(3,1) NOT NULL, part decimal(2,2) NOT NULL, total decimal(10,2) NOT NULL)")
			require.NoError(t, err)

			rep, err := synth.Run(ctx, synth.Config{Engine: engine, Database: "app", Runner: db, Seed: 4, Lang: "es",
				Rows: 60})

			require.NoError(t, err)
			assert.Empty(t, rep.Warnings)
			require.Len(t, rep.Tables, 1)
			assert.Equal(t, 60, rep.Tables[0].Rows)
		})
	}
}

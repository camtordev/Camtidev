package seed_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed"
)

// dbSystem is a system whose database container answers the introspection of one table and records the inserts.
type dbSystem struct {
	fakeSystem
	inserts []string
}

func (d *dbSystem) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	if comp != "db" {
		return d.fakeSystem.Exec(ctx, comp, env, cmd...)
	}
	d.calls = append(d.calls, call{comp, env, cmd})
	sql := cmd[len(cmd)-1]
	switch {
	case strings.Contains(sql, "FROM information_schema.columns c LEFT JOIN"):
		return "t\tid\tinteger\tNO\tPRI\tauto\t0\nt\temail\tcharacter varying\tNO\t\t\t100", nil
	case strings.HasPrefix(sql, "SELECT count(*)"):
		return "0", nil
	case strings.HasPrefix(sql, "INSERT"):
		d.inserts = append(d.inserts, sql)
	}
	return "", nil
}

// T-DAT-03.1 at the level of the seeder: after the seeders of the project, the empty tables get synthetic rows and
// the report says so; without Synthetic nothing is generated.
func TestDAT03_SeederFillsEmptyTablesAfterTheProjectSeeders(t *testing.T) {
	sys := &dbSystem{fakeSystem: fakeSystem{framework: "laravel"}}
	in := seed.Input{System: sys, SrcDir: laravelSrc(t), Database: &seed.Database{Service: "db",
		Engine: sandbox.EnginePostgres}, Synthetic: &seed.Synthetic{Seed: 7, Lang: "en", Rows: 5}}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)

	require.NoError(t, err)
	require.NotNil(t, rep.Synthetic)
	assert.Equal(t, 5, rep.Synthetic.Tables[0].Rows)
	require.Len(t, sys.inserts, 1)
	assert.Contains(t, sys.inserts[0], `INSERT INTO "t"`)

	sys2 := &dbSystem{fakeSystem: fakeSystem{framework: "laravel"}}
	in.System, in.Synthetic = sys2, nil
	rep, err = seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err)
	assert.Nil(t, rep.Synthetic)
	assert.Empty(t, sys2.inserts)
}

func TestDAT03_EmptySchemaGeneratesNothing(t *testing.T) {
	sys := &fakeSystem{framework: "laravel"} // its database answers "done" to everything: no schema
	in := seed.Input{System: sys, SrcDir: laravelSrc(t), Database: &seed.Database{Service: "db",
		Engine: sandbox.EnginePostgres}, Synthetic: &seed.Synthetic{Seed: 1}}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err, "an empty schema is not an error: there is nothing to fill")
	assert.Empty(t, rep.Synthetic.Tables)
}

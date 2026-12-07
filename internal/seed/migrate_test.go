package seed_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// migrationSystem answers the migrations, the schema query and the rest.
type migrationSystem struct {
	migrateOut string
	migrateErr error
	schemaOut  string
	components []string
}

func (m *migrationSystem) Exec(_ context.Context, comp string, _ map[string]string, cmd ...string) (string, error) {
	m.components = append(m.components, comp+": "+strings.Join(cmd, " "))
	joined := strings.Join(cmd, " ")
	switch {
	case strings.Contains(joined, "artisan migrate"):
		return m.migrateOut, m.migrateErr
	case cmd[0] == "mysql" || cmd[0] == "psql":
		return m.schemaOut, nil
	}
	return "done", nil
}

func (m *migrationSystem) WebComponent() string { return "app" }
func (m *migrationSystem) WebFramework() string { return "laravel" }

const brokenMigration = `
   INFO  Running migrations.

  0001_01_01_000000_create_users_table ................................. 12ms DONE
  2026_01_01_000000_create_customers_table ............................. RUNNING

  Illuminate\Database\QueryException
  SQLSTATE[42S01]: Base table or view already exists: 1050 Table 'customers' already exists
`

// T-DAT-01.2 (U): a failed migration stops the stage and the error names the migration.
func TestDAT01_2_FailedMigrationNamesTheMigration(t *testing.T) {
	sys := &migrationSystem{migrateOut: brokenMigration, migrateErr: errors.New("exit status 1")}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t)})

	require.ErrorIs(t, err, seed.ErrMigrationFailed)
	var me *seed.MigrationError
	require.ErrorAs(t, err, &me)
	assert.Equal(t, "2026_01_01_000000_create_customers_table", me.Migration)
	assert.Contains(t, me.Detail, "Table 'customers' already exists")
	assert.Contains(t, err.Error(), "2026_01_01_000000_create_customers_table")
	assert.Empty(t, rep.Questions, "there is no question to continue without a schema")
	assert.Len(t, sys.components, 1, "the seeders do not run")
}

// T-DAT-01.1 (U): after the migrations the schema of the sandbox database is read and kept.
func TestDAT01_1_SchemaIsReadAfterTheMigrations(t *testing.T) {
	sys := &migrationSystem{schemaOut: "customers\tid\tbigint unsigned\tNO\tPRI\n" +
		"customers\temail\tvarchar(255)\tNO\t\ncustomers\tnotes\ttext\tYES\t\n" +
		"users\tid\tbigint unsigned\tNO\tPRI\n"}

	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t),
		Database: &seed.Database{Service: "db", Engine: "mysql"}})

	require.NoError(t, err)
	require.NotNil(t, rep.Schema)
	assert.Equal(t, seed.Schema{Tables: []seed.Table{
		{Name: "customers", Columns: []seed.Column{
			{Name: "id", Type: "bigint unsigned", Key: "primary"},
			{Name: "email", Type: "varchar(255)"},
			{Name: "notes", Type: "text", Nullable: true}}},
		{Name: "users", Columns: []seed.Column{{Name: "id", Type: "bigint unsigned", Key: "primary"}}},
	}}, *rep.Schema)
	assert.True(t, strings.HasPrefix(sys.components[1], "db: mysql "), "the schema is read in the database container")
}

func TestDAT01_SchemaForPostgresAndUnknownEngine(t *testing.T) {
	sys := &migrationSystem{schemaOut: "customers\tid\tbigint\tNO\tPRI\n"}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t),
		Database: &seed.Database{Service: "db", Engine: "postgresql"}})
	require.NoError(t, err)
	require.NotNil(t, rep.Schema)
	assert.Equal(t, "primary", rep.Schema.Tables[0].Columns[0].Key)

	rep, err = seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: laravelSrc(t),
		Database: &seed.Database{Service: "db", Engine: "oracle"}})
	require.NoError(t, err, "a schema that cannot be read is a warning")
	assert.Nil(t, rep.Schema)
	assert.NotEmpty(t, rep.Warnings)
}

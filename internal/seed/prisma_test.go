package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// expressSystem is a migrationSystem without a framework that migrates.
type expressSystem struct{ *migrationSystem }

func (expressSystem) WebFramework() string { return "express" }

func prismaSrc(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"src/prisma/schema.prisma", "src/prisma/migrations/1_init/migration.sql",
		"node_modules/x/schema.prisma"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte("x"), 0o600))
	}
	return dir
}

// T-DAT-01.1: the migrations of Prisma are applied to an empty database, and only to an empty one.
func TestDAT01_1_PrismaMigrationsOnAnEmptyDatabase(t *testing.T) {
	const deploy = "prisma migrate deploy --schema 'src/prisma/schema.prisma'"
	for schema, want := range map[string]bool{"": true, "article\tid\tinteger\tNO\tPRI\n": false} {
		sys := expressSystem{&migrationSystem{schemaOut: schema}}

		_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: prismaSrc(t),
			Database: &seed.Database{Service: "db", Engine: "postgresql"}})

		require.NoError(t, err)
		assert.Equal(t, want, strings.Contains(strings.Join(sys.components, "\n"), deploy), "schema %q", schema)
	}
}

// T-DAT-01.1: a project with a schema of Prisma and no migrations gets its tables from the schema.
func TestDAT01_1_PrismaSchemaWithoutMigrations(t *testing.T) {
	src := prismaSrc(t)
	require.NoError(t, os.RemoveAll(filepath.Join(src, "src", "prisma", "migrations")))
	sys := expressSystem{&migrationSystem{}}

	_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: src,
		Database: &seed.Database{Service: "db", Engine: "postgresql"}})

	require.NoError(t, err)
	ran := strings.Join(sys.components, "\n")
	assert.Contains(t, ran, "prisma db push --skip-generate --schema 'src/prisma/schema.prisma'")
	assert.NotContains(t, ran, "migrate deploy")
}

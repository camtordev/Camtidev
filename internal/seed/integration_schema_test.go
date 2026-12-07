//go:build integration

package seed_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed"
)

// F-LAR cannot be built in the cloud session (BL-001); these tests run on a machine with normal network access.

var createdTable = regexp.MustCompile(`Schema::create\('(\w+)'`)

func larDatabase() *seed.Database {
	return &seed.Database{Service: sandbox.DBService, Engine: sandbox.EngineMySQL}
}

// TestDAT01_1_SchemaIsTheOneOfTheMigrations: the tables of the sandbox database are the ones the migrations create.
func TestDAT01_1_SchemaIsTheOneOfTheMigrations(t *testing.T) {
	sys, src := startLar(t, "dat0101lar", nil)
	rep, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src, Database: larDatabase()})
	require.NoError(t, err)
	require.NotNil(t, rep.Schema)

	have := map[string][]string{}
	for _, tb := range rep.Schema.Tables {
		for _, c := range tb.Columns {
			have[tb.Name] = append(have[tb.Name], c.Name)
		}
	}
	files, err := filepath.Glob(filepath.Join(src, "database", "migrations", "*.php"))
	require.NoError(t, err)
	for _, f := range files {
		data, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range createdTable.FindAllStringSubmatch(string(data), -1) {
			assert.Contains(t, have, m[1], "table %s of %s", m[1], filepath.Base(f))
		}
	}
	assert.Subset(t, have["customers"], []string{"id", "email"})
}

// TestDAT01_2_BrokenMigrationIsReportedByName: a migration that throws stops the stage and is named.
func TestDAT01_2_BrokenMigrationIsReportedByName(t *testing.T) {
	sys, src := startLar(t, "dat0102lar", func(src string) {
		broken := "<?php\nuse Illuminate\\Database\\Migrations\\Migration;\nreturn new class extends Migration {\n" +
			"    public function up(): void { throw new \\RuntimeException('migracion rota a proposito'); }\n};\n"
		path := filepath.Join(src, "database", "migrations", "2099_01_01_000000_broken_on_purpose.php")
		require.NoError(t, os.WriteFile(path, []byte(broken), 0o600))
	})
	_, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src, Database: larDatabase()})

	require.ErrorIs(t, err, seed.ErrMigrationFailed)
	var me *seed.MigrationError
	require.ErrorAs(t, err, &me)
	assert.Equal(t, "2099_01_01_000000_broken_on_purpose", me.Migration)
}

// TestDAT01_3_ExternalDatabaseHostIsIgnored: a .env.example that points to another host does not make the
// application connect there: it uses the sandbox database and the migrations leave data in it.
func TestDAT01_3_ExternalDatabaseHostIsIgnored(t *testing.T) {
	const external = "db-produccion.invalid"
	sys, src := startLar(t, "dat0103lar", func(src string) {
		path := filepath.Join(src, ".env.example")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		text := regexp.MustCompile(`(?m)^DB_HOST=.*$`).ReplaceAllString(string(data), "DB_HOST="+external)
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	})
	_, err := seed.New(seed.Deps{}).Prepare(ctx(t), seed.Input{System: sys, SrcDir: src, Database: larDatabase()})
	require.NoError(t, err)

	out, err := sys.Exec(ctx(t), sys.Web, nil, "sh", "-c", "env")
	require.NoError(t, err)
	assert.NotContains(t, out, external)
	assert.True(t, strings.Contains(out, "DB_HOST="+sandbox.DBService))
	assert.Equal(t, "5", scalar(t, sys, "select count(*) from customers where email like '%@clientes.test'"))
}

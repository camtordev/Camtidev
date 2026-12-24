package seed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-02.1: Laravel before 8 keeps its seeders in database/seeds.
func TestDAT02_1_SeedersOfOldLaravel(t *testing.T) {
	src := t.TempDir()
	assert.Empty(t, adapters["laravel"].commands(src))
	require.NoError(t, os.MkdirAll(filepath.Join(src, "database", "seeds"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(src, "database", "seeds", "DatabaseSeeder.php"), nil, 0o600))
	assert.Equal(t, []string{"php artisan db:seed --force"}, adapters["laravel"].commands(src))
}

// oldTinker is an application whose Tinker has no option to run a text.
type oldTinker struct{ commands [][]string }

func (s *oldTinker) Exec(_ context.Context, _ string, _ map[string]string, cmd ...string) (string, error) {
	s.commands = append(s.commands, cmd)
	if strings.Contains(strings.Join(cmd, " "), "tinker") {
		return `The "--execute" option does not exist.`, errors.New("exit status 1")
	}
	return "bunji-user-ok", nil
}

func (s *oldTinker) WebComponent() string { return "app" }
func (s *oldTinker) WebFramework() string { return "laravel" }

// CA-DAT-04.1: the test user is of the model of the configuration, and an old Tinker does not stop it.
func TestDAT04_1_UserOfOldLaravel(t *testing.T) {
	sys := &oldTinker{}
	_, err := New(Deps{}).Prepare(context.Background(), Input{System: sys, SrcDir: t.TempDir(),
		Commands: []string{"true"}, Roles: []Role{{Name: "a", Users: []User{{Login: "a@b.test", Password: "x"}}}}})

	require.NoError(t, err)
	last := sys.commands[len(sys.commands)-1]
	assert.Equal(t, []string{"php", "-r"}, last[:2])
	assert.Contains(t, last[2], "bootstrap/app.php")
	assert.Contains(t, laravelUser, "config('auth.providers.users.model')")
}

// CA-DAT-03.1: the schema and the data are read without the password in the command line, whose warning arrived in the
// middle of the rows and gave a table named "mysql: admin".
func TestDAT03_1_NoWarningOfThePassword(t *testing.T) {
	sys := &oldTinker{}
	db := Database{Service: "db", Engine: "mysql"}
	_, _ = introspect(context.Background(), sys, db)
	_, _ = dbRunner{sys: sys, db: db}.Query(context.Background(), "SELECT 1")
	require.Len(t, sys.commands, 2)
	for _, c := range sys.commands {
		assert.NotContains(t, strings.Join(c, " "), " -p")
	}
}

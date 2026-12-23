package seed

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSQLitePathReadsTheURLsOfTheFrameworks(t *testing.T) {
	cases := []struct {
		url, want string
		ok        bool
	}{
		{"sqlite:////app/db.sqlite3", "/app/db.sqlite3", true}, // dj-database-url, absolute
		{"sqlite:///data-dev.sqlite", "data-dev.sqlite", true}, // SQLAlchemy, relative
		{"sqlite+pysqlite:///x/app.db?timeout=5", "x/app.db", true},
		{"sqlite://", "", false},
		{"sqlite:///:memory:", "", false},
		{"postgres://u:p@db/app", "", false},
		{"sqlitex:///a.db", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := sqlitePath(c.url)
		assert.Equal(t, c.ok, ok, c.url)
		assert.Equal(t, c.want, got, c.url)
	}
}

func TestConfiguredSQLiteResolvesRelativePaths(t *testing.T) {
	paths, why := configuredSQLite(map[string]string{"PWD": "/app", "DATABASE_URL": "sqlite:///db.sqlite3"})
	assert.Equal(t, []string{"/app/db.sqlite3", "/app/instance/db.sqlite3"}, paths, "Flask-SQLAlchemy 3 uses instance/")
	assert.Equal(t, "DATABASE_URL", why)

	paths, why = configuredSQLite(map[string]string{"PWD": "/var/www/html", "DB_CONNECTION": "sqlite",
		"DB_DATABASE": "database/database.sqlite"})
	assert.Equal(t, []string{"/var/www/html/database/database.sqlite"}, paths, "Laravel")
	assert.Equal(t, "DB_DATABASE", why)

	paths, _ = configuredSQLite(map[string]string{"PWD": "/app", "DATABASE_URL": "postgres://db/app",
		"DB_CONNECTION": "mysql", "DB_DATABASE": "app"})
	assert.Empty(t, paths, "not SQLite")
}

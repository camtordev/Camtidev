package stack_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-ANA-01.1: the database of a Rails project is the one of its development environment, not the one that its Gemfile
// has for production.
func TestANA01_1_DatabaseOfRails(t *testing.T) {
	const production = "\nproduction:\n  adapter: postgresql\n  url: <%= ENV['DATABASE_URL'] %>\n"
	for name, c := range map[string]struct{ yml, engine string }{
		"merged": {"default: &default\n  adapter: postgresql\n\ndevelopment:\n  <<: *default\n  database: x\n",
			"postgresql"},
		"own":     {"development:\n  adapter: mysql2\n  database: x\n" + production, "mysql"},
		"sqlite":  {"default: &default\n  adapter: sqlite3\ndevelopment:\n  <<: *default\n" + production, "sqlite"},
		"comment": {"development:\n  # adapter: mysql2\n  adapter: postgresql\n", "postgresql"},
	} {
		rep := detect(t, project(t, map[string]string{"Gemfile": "gem 'rails'\ngem 'pg'\ngem 'sqlite3'\n",
			"config/database.yml": c.yml}))

		if assert.Len(t, rep.Databases, 1, name) {
			assert.Equal(t, c.engine, rep.Databases[0].Engine, name)
			assert.Equal(t, "config/database.yml", rep.Databases[0].Evidence, name)
		}
	}
}

// CA-ANA-01.1: without config/database.yml, Rails takes the address from DATABASE_URL and only the driver says the
// engine (webauthn-with-devise).
func TestANA01_1_DatabaseOfRailsByItsDriver(t *testing.T) {
	rep := detect(t, project(t, map[string]string{"Gemfile": "gem 'rails', '~> 6.1'\ngem \"pg\", \"~> 1.1\"\n"}))

	if assert.Len(t, rep.Databases, 1) {
		assert.Equal(t, "postgresql", rep.Databases[0].Engine)
	}
}

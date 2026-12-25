package sandbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-01: the recipe names the SQL database of the compose file of the project when it is the only one.
func TestEJE01_DatabaseOfTheProjectsCompose(t *testing.T) {
	for file, want := range map[string]*recipe.ComposeDatabase{
		"image: postgres:16-alpine":                      {Service: "store", Engine: "postgresql"},
		"image: docker.io/bitnami/mariadb@sha256:00":     {Service: "store", Engine: "mysql"},
		"image: postgis/postgis:16":                      {Service: "store", Engine: "postgresql"},
		"image: mysql\n  other:\n    image: postgres:16": nil,
		"image: phpmyadmin/phpmyadmin":                   nil,
		"image: prom/mysqld-exporter":                    nil,
		"build: .\n    image: mysql":                     nil,
	} {
		pc, err := sandbox.ParseProjectCompose([]byte("services:\n  app:\n    build: .\n    ports: ['80:80']\n" +
			"  store:\n    " + file + "\n"))
		require.NoError(t, err)
		assert.Equal(t, want, pc.Database(), file)
	}
}

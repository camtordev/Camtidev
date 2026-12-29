package cascade

import (
	"path/filepath"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// noPrismaTables matches what Prisma says of a database without its tables, or of a file of SQLite that is not there.
var noPrismaTables = regexp.MustCompile("Unable to open the database file|does not exist in the current database|" +
	`\bP2021\b|\bP1003\b`)

const (
	prismaFile    = "prisma/schema.prisma"
	prismaMigrate = "npx --no-install prisma migrate deploy --schema " + prismaFile
	prismaPush    = "npx --no-install prisma db push --skip-generate --schema " + prismaFile
)

// createTablesFirst makes, once, a server that reads its database as it starts create its tables before: the author
// did it by hand the first time, with the migrations or, without any, from the schema.
func createTablesFirst(c *recipe.Component, dir string, pkg nodePackage, log string) bool {
	if !noPrismaTables.MatchString(log) || !fileExists(filepath.Join(dir, filepath.FromSlash(prismaFile))) {
		return false
	}
	start := c.BuildEnv[railpackStartCmd]
	if start == "" && pkg.Scripts["start"] != "" {
		start = "npm run start"
	}
	command := prismaPush
	if found, _ := filepath.Glob(filepath.Join(dir, "prisma", "migrations", "*", "migration.sql")); len(found) > 0 {
		command = prismaMigrate
	}
	if start == "" || start == command || len(start) > len(command) && start[:len(command)] == command {
		return false
	}
	setVar(&c.BuildEnv, railpackStartCmd, command+" && "+start)
	return true
}

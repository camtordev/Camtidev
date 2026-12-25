package sandbox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// A Rails application may have several databases, each one with a name in config/database.yml: a new one of Rails 8 has
// one for its cache, one for its queues and one for its channels. DATABASE_URL is only of the first, and without the
// others the application stops when it starts its queues (FitPlan). Rails reads the address of each one from a variable
// with its name.

var (
	// namedDatabase matches the names under each environment of database.yml, which hold more settings.
	namedDatabase = regexp.MustCompile(`(?m)^  (\w+):[ \t]*(?:&\w+)?[ \t]*(?:#.*)?\r?\n(?:[ \t]*(?:#.*)?\r?\n)*    +\S`)
	// notDatabases are the settings of a single database that hold others.
	notDatabases = []string{"primary", "variables", "options", "advisory_locks", "replica"}
)

// railsDatabases gives the other databases of the application at dir an address of their own in the server of the
// sandbox, where the application creates them. The user of MySQL cannot create any, and its root can.
func railsDatabases(vars map[string]string, rc recipe.Recipe, dir string) {
	db, ok := serviceOf(rc, recipe.KindDatabase)
	if !ok {
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "config", "database.yml"))
	if err != nil {
		return // without the file, the application only has DATABASE_URL
	}
	scheme, user := "postgresql", DBUser
	if db.Engine == EngineMySQL {
		scheme, user = "mysql2", "root"
	}
	for _, m := range namedDatabase.FindAllStringSubmatch(string(data), -1) {
		if slices.Contains(notDatabases, m[1]) {
			continue
		}
		vars[strings.ToUpper(m[1])+"_DATABASE_URL"] = scheme + "://" + user + ":" + DBPassword + "@" + db.Name + ":" +
			strconv.Itoa(db.Port) + "/" + DBName + "_" + m[1]
	}
}

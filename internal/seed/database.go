package seed

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func (db Database) name() string     { return cmp.Or(db.Name, sandbox.DBName) }
func (db Database) user() string     { return cmp.Or(db.User, sandbox.DBUser) }
func (db Database) password() string { return cmp.Or(db.Password, sandbox.DBPassword) }

// client returns the command that runs a query in the container of the database, and its environment. The password
// never goes in the command line: there the client of MySQL writes a warning, which arrives in the middle of the rows
// and gave a table named "mysql: admin".
func (db Database) client(sql string) ([]string, map[string]string) {
	if db.Engine == sandbox.EnginePostgres {
		return []string{"psql", "-U", db.user(), "-d", db.name(), "-At", "-F", "\t", "-c", sql},
			map[string]string{"PGPASSWORD": db.password()}
	}
	return []string{"mysql", sandbox.MySQLCharset, "-N", "-B", "-u" + db.user(), db.name(), "-e", sql},
		map[string]string{"MYSQL_PWD": db.password()}
}

// DatabaseOf returns the database service of the sandbox in the recipe, or nil.
func DatabaseOf(rc recipe.Recipe) *Database {
	for _, s := range rc.Services {
		if s.Kind == recipe.KindDatabase {
			return &Database{Service: s.Name, Engine: s.Engine}
		}
	}
	return nil
}

// runningDatabase returns the database of a running system: the one of the sandbox or the one that the compose file of
// the project starts. Of the second, the name and the credentials are read from its own container, where the compose
// file has already put them, so nothing has to be written in the recipe. It is nil with a reason when the container
// does not say them or refuses them: the system works all the same, only without data of ours.
func runningDatabase(ctx context.Context, sys System, rc recipe.Recipe) (db *Database, reason string) {
	if db := DatabaseOf(rc); db != nil || rc.Compose == nil || rc.Compose.Database == nil {
		return db, ""
	}
	own := rc.Compose.Database
	out, err := sys.Exec(ctx, own.Service, nil, "env")
	if err != nil {
		return nil, fmt.Sprintf("the environment of %s cannot be read: %s", own.Service, lastLine(out, nil))
	}
	db = &Database{Service: own.Service, Engine: own.Engine}
	if db.identify(variables(out)); db.Name == "" || db.User == "" || db.Password == "" {
		return nil, "the service " + own.Service + " does not say its database, its user or its password"
	}
	if out, err := (dbRunner{sys: sys, db: *db}).Query(ctx, "SELECT 1"); err != nil {
		return nil, fmt.Sprintf("the service %s does not answer: %s", own.Service, lastLine(out, nil))
	}
	return db, ""
}

// identify takes the names from the variables of the official images. The root of MySQL is the one that can restore a
// copy; PostgreSQL has a single user, the owner, and its image names the database as the user by default.
func (db *Database) identify(vars map[string]string) {
	if db.Engine == sandbox.EnginePostgres {
		db.User = cmp.Or(vars["POSTGRES_USER"], "postgres")
		db.Name = cmp.Or(vars["POSTGRES_DB"], db.User)
		// Without a password, or with one in a file, the image trusts who connects from inside the container.
		db.Password = cmp.Or(vars["POSTGRES_PASSWORD"], "trust")
		return
	}
	of := func(name string) string { return cmp.Or(vars["MYSQL_"+name], vars["MARIADB_"+name]) }
	db.Name = of("DATABASE")
	if db.User, db.Password = "root", of("ROOT_PASSWORD"); db.Password == "" {
		db.User, db.Password = of("USER"), of("PASSWORD")
	}
}

// plainWord matches what a shell reads as it is.
var plainWord = regexp.MustCompile(`^[\w.@:/-]+$`)

// shellQuote writes a word for a shell.
func shellQuote(word string) string {
	if plainWord.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// variables reads the output of env.
func variables(out string) map[string]string {
	vars := map[string]string{}
	for line := range strings.Lines(out) {
		if name, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok {
			vars[name] = value
		}
	}
	return vars
}

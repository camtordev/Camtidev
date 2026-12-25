package seed

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ownDatabase is a system started with the compose file of the project: its database service has vars, and answers to
// the client that gives the password.
type ownDatabase struct {
	vars, password string
	calls          []string
}

func (o *ownDatabase) WebComponent() string { return "app" }
func (o *ownDatabase) WebFramework() string { return "" }

func (o *ownDatabase) Exec(_ context.Context, service string, env map[string]string, cmd ...string) (string, error) {
	if service != "store" {
		return "", errors.New("no such service")
	}
	if slices.Equal(cmd, []string{"env"}) {
		return o.vars, nil
	}
	o.calls = append(o.calls, strings.Join(cmd, " "))
	if env["PGPASSWORD"]+env["MYSQL_PWD"] != o.password {
		return "ERROR 1045: Access denied\n", errors.New("exit status 1")
	}
	return "1\n", nil
}

// CA-DAT-03.1: the database that the compose file of the project starts gets data too, with the name and the
// credentials that its container has, and never the ones of the sandbox (inventory-management-system).
func TestDAT03_1_DatabaseOfTheProjectsCompose(t *testing.T) {
	for name, c := range map[string]struct {
		engine, vars, password string
		want                   *Database
		reason                 string
	}{
		"postgres": {sandbox.EnginePostgres, "PATH=/bin\nPOSTGRES_USER=shop\nPOSTGRES_DB=inventory\n" +
			"POSTGRES_PASSWORD=a=b\n",
			"a=b", &Database{Name: "inventory", User: "shop", Password: "a=b"}, ""},
		"postgres by default": {sandbox.EnginePostgres, "POSTGRES_HOST_AUTH_METHOD=trust\n", "trust",
			&Database{Name: "postgres", User: "postgres", Password: "trust"}, ""},
		"mysql with its root": {sandbox.EngineMySQL, "MYSQL_ROOT_PASSWORD=r\nMYSQL_DATABASE=shop\nMYSQL_USER=u\n" +
			"MYSQL_PASSWORD=p\n", "r", &Database{Name: "shop", User: "root", Password: "r"}, ""},
		"mariadb without it": {sandbox.EngineMySQL, "MARIADB_RANDOM_ROOT_PASSWORD=1\nMARIADB_DATABASE=shop\n" +
			"MARIADB_USER=u\nMARIADB_PASSWORD=word-9\n", "word-9",
			&Database{Name: "shop", User: "u", Password: "word-9"}, ""},
		"nothing said": {sandbox.EngineMySQL, "PATH=/bin\n", "p", nil, "does not say"},
		"another password": {sandbox.EngineMySQL, "MYSQL_ROOT_PASSWORD=old\nMYSQL_DATABASE=shop\n", "new", nil,
			"Access denied"},
	} {
		t.Run(name, func(t *testing.T) {
			sys := &ownDatabase{vars: c.vars, password: c.password}
			rc := recipe.Recipe{Method: recipe.MethodCompose, Compose: &recipe.Compose{File: "compose.yml",
				WebService: "app", Port: 80, Database: &recipe.ComposeDatabase{Service: "store", Engine: c.engine}}}

			db, reason := runningDatabase(t.Context(), sys, rc)

			if c.want != nil {
				c.want.Service, c.want.Engine = "store", c.engine
			}
			assert.Equal(t, c.want, db)
			assert.Contains(t, reason, c.reason)
			if len(c.password) > 3 {
				assert.NotContains(t, strings.Join(sys.calls, "\n"), c.password, "not in the command line")
			}
		})
	}
}

// The database of the sandbox keeps its credentials, and a system without any has none.
func TestDAT03_1_DatabaseOfTheSandbox(t *testing.T) {
	service, _ := sandbox.DatabaseService("mysql")
	db, reason := runningDatabase(t.Context(), &ownDatabase{}, recipe.Recipe{Services: []recipe.Service{service}})
	assert.Equal(t, &Database{Service: "db", Engine: "mysql"}, db)
	assert.Empty(t, reason)
	cmd, env := db.client("SELECT 1")
	assert.Equal(t, "mysql --default-character-set=utf8mb4 -N -B -usandbox app -e SELECT 1", strings.Join(cmd, " "))
	assert.Equal(t, map[string]string{"MYSQL_PWD": "sandbox"}, env)

	db, reason = runningDatabase(t.Context(), &ownDatabase{}, recipe.Recipe{Compose: &recipe.Compose{}})
	assert.Nil(t, db)
	assert.Empty(t, reason)
}

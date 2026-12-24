package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/seed/sqldump"
)

const (
	// loadsSQL marks in the recipe a database that loads the SQL files of the project when it is created.
	loadsSQL = "BUNJI_PROJECT_SQL"
	// sqlScriptName and sqlLoaderName are the files of the work directory with the statements and with what loads them.
	sqlScriptName = "project.sql"
	sqlLoaderName = "project-sql.sh"
	// initFolder is where the images of MySQL and PostgreSQL look for what to run on a new database.
	initFolder   = "/docker-entrypoint-initdb.d/"
	sqlScriptDir = "/etc/bunji/"
)

// WithProjectSQL makes the database service of rc load the SQL files of the project before any component starts, and
// reports whether that changes anything: the project at src has them, and it was not done yet. The data stage loads
// them too, but only in a system that started, and some applications stop when a table is not there.
func WithProjectSQL(rc *recipe.Recipe, src string) bool {
	i := slices.IndexFunc(rc.Services, func(s recipe.Service) bool { return s.Kind == recipe.KindDatabase })
	if i < 0 || rc.Services[i].Env[loadsSQL] != "" || len(sqldump.Find(src, rc.Services[i].Engine)) == 0 {
		return false
	}
	env := map[string]string{loadsSQL: "1"}
	for k, v := range rc.Services[i].Env {
		env[k] = v
	}
	rc.Services[i].Env = env
	return true
}

// writeProjectSQL writes the files that the marked database mounts. The statements that fail are left out and the rest
// is loaded, as in the data stage: an error there would stop the database.
func writeProjectSQL(rc recipe.Recipe, t Target) error {
	for _, s := range rc.Services {
		if s.Env[loadsSQL] == "" {
			continue
		}
		var script strings.Builder
		latin := false
		for _, f := range sqldump.Find(t.SrcDir, s.Engine) {
			script.WriteString(f.Script(s.Engine) + "\n")
			latin = latin || f.Latin()
		}
		files := map[string]string{sqlScriptName: script.String(), sqlLoaderName: sqlLoader(s.Engine, latin)}
		for name, text := range files {
			// The process of the database runs as another user.
			if err := os.WriteFile(filepath.Join(t.WorkDir, name), []byte(text), 0o644); err != nil {
				return fmt.Errorf("sandbox: write %s: %w", name, err)
			}
		}
	}
	return nil
}

// sqlLoader returns the script that the image of the database reads on its first start.
func sqlLoader(engine string, latin bool) string {
	file := sqlScriptDir + sqlScriptName
	if engine == EnginePostgres {
		charset := "UTF8"
		if latin {
			charset = "LATIN1"
		}
		return "PGCLIENTENCODING=" + charset + ` psql -X -q -o /dev/null -U "$POSTGRES_USER" -d "$POSTGRES_DB" -f ` +
			file + " || true\n"
	}
	charset := "utf8mb4"
	if latin {
		charset = "latin1"
	}
	return "docker_process_sql --force --default-character-set=" + charset + " < " + file + " || true\n"
}

// loadSQL mounts the files in the service of a marked database. That one is ready only when it answers on the network:
// while it loads, it answers only inside its container.
func loadSQL(svc *composeService, s recipe.Service) {
	if s.Env[loadsSQL] == "" {
		return
	}
	svc.Volumes = append(svc.Volumes, "./"+sqlScriptName+":"+sqlScriptDir+sqlScriptName+":ro",
		"./"+sqlLoaderName+":"+initFolder+sqlLoaderName+":ro")
	if s.Engine == EnginePostgres && svc.Healthcheck != nil {
		svc.Healthcheck.Test = append(slices.Clone(svc.Healthcheck.Test), "-h", "127.0.0.1")
	}
}

package seed

import (
	"context"
	"fmt"
	"path"
	"strings"
)

// probeScript prints the database variables of the component, its working directory and the SQLite client it has.
const probeScript = `for v in DATABASE_URL SQLALCHEMY_DATABASE_URI DATABASE_URI DB_CONNECTION DB_DATABASE; do ` +
	`x=$(printenv "$v"); [ -n "$x" ] && printf '%s=%s\n' "$v" "$x"; done; printf 'PWD=%s\n' "$(pwd)"; ` +
	`if command -v sqlite3 >/dev/null 2>&1; then echo TOOL=sqlite3; ` +
	`elif command -v python3 >/dev/null 2>&1; then echo TOOL=python3; ` +
	`elif command -v php >/dev/null 2>&1 && php -r 'exit(class_exists("SQLite3") ? 0 : 1);'; ` +
	`then echo TOOL=php; ` +
	`elif command -v bundle >/dev/null 2>&1 && bundle exec ruby -W0 -e 'require "sqlite3"' >/dev/null 2>&1; ` +
	`then echo TOOL=ruby; ` +
	`elif command -v node >/dev/null 2>&1 && node -e 'require("node:sqlite").backup.name' >/dev/null 2>&1; ` +
	`then echo TOOL=node; fi`

// existingScript prints the arguments that are regular files.
const existingScript = `for f in "$@"; do [ -f "$f" ] && printf '%s\n' "$f"; done; true`

// searchScript lists the SQLite-looking files under the working directory (or the usual application folders when it
// is the root), without dependencies, virtual environments or the repository metadata.
const searchScript = `d=$(pwd); [ "$d" = / ] && d="/app /code /srv /usr/src/app /var/www"; ` +
	`for r in $d; do [ -d "$r" ] && find "$r" -maxdepth 4 \( -name node_modules -o -name .git -o -name .venv ` +
	`-o -name venv -o -name site-packages -o -name __pycache__ -o -name vendor \) -prune -o -type f ` +
	`\( -name '*.sqlite3' -o -name '*.sqlite' -o -name '*.db' \) -print; done | sort | head -n 20`

// sqliteTarget is the SQLite file chosen for the synthetic data, the client that opens it and why it was chosen.
type sqliteTarget struct {
	runner sqliteRunner
	why    string
}

// locateSQLite finds the SQLite file of the web component: the one its configuration names, else the only file with
// tables under its working directory. Every failure is a reason to skip, never a guess.
func locateSQLite(ctx context.Context, sys System) (sqliteTarget, error) {
	comp := sys.WebComponent()
	out, err := sys.Exec(ctx, comp, nil, "sh", "-c", probeScript)
	if err != nil {
		return sqliteTarget{}, fmt.Errorf("cannot inspect %s: %s", comp, lastLine(out, err))
	}
	probe := keyValues(out)
	r := sqliteRunner{sys: sys, component: comp, tool: probe["TOOL"]}
	if r.tool == "" {
		return sqliteTarget{}, fmt.Errorf(
			"no sqlite3 or python3 in %s, nor PHP or a recent Node, to open a SQLite file", comp)
	}
	if paths, why := configuredSQLite(probe); len(paths) > 0 {
		found, err := r.withTables(ctx, existing(ctx, sys, comp, paths))
		if err != nil {
			return sqliteTarget{}, fmt.Errorf("%s: %w", why, err)
		}
		if found != "" {
			r.file = found
			return sqliteTarget{runner: r, why: why}, nil
		}
	}
	out, err = sys.Exec(ctx, comp, nil, "sh", "-c", searchScript)
	if err != nil {
		return sqliteTarget{}, fmt.Errorf("cannot search %s: %s", comp, lastLine(out, err))
	}
	found, err := r.withTables(ctx, splitLines(out))
	if err != nil || found == "" {
		return sqliteTarget{}, orNoFile(err, comp, probe["PWD"])
	}
	r.file = found
	return sqliteTarget{runner: r, why: "only SQLite file with tables under " + probe["PWD"]}, nil
}

func orNoFile(err error, comp, dir string) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("no database service with tables and no SQLite file with tables in %s under %s", comp, dir)
}

// withTables returns the only file of files that is a SQLite database with tables; "" when none, an error when
// there are several.
func (r sqliteRunner) withTables(ctx context.Context, files []string) (string, error) {
	var with []string
	for _, f := range files {
		if r.hasUserTables(ctx, f) {
			with = append(with, f)
		}
	}
	switch len(with) {
	case 0:
		return "", nil
	case 1:
		return with[0], nil
	default:
		return "", fmt.Errorf("several SQLite files with tables (%s); set DATABASE_URL in config.yml",
			strings.Join(with, ", "))
	}
}

// configuredSQLite returns the absolute paths the configuration of the component points to, and the variable that
// names them. A relative path is resolved against the working directory and, as Flask-SQLAlchemy 3 does, against
// the instance folder.
func configuredSQLite(probe map[string]string) ([]string, string) {
	wd := probe["PWD"]
	// The variables of the database URL of dj-database-url, Flask-SQLAlchemy and similar, in this order.
	for _, v := range []string{"DATABASE_URL", "SQLALCHEMY_DATABASE_URI", "DATABASE_URI"} {
		if p, ok := sqlitePath(probe[v]); ok {
			return resolve(wd, p, true), v
		}
	}
	if strings.EqualFold(probe["DB_CONNECTION"], "sqlite") && probe["DB_DATABASE"] != "" {
		return resolve(wd, probe["DB_DATABASE"], false), "DB_DATABASE"
	}
	return nil, ""
}

func resolve(wd, p string, instance bool) []string {
	if path.IsAbs(p) {
		return []string{path.Clean(p)}
	}
	out := []string{path.Join(wd, p)}
	if instance {
		out = append(out, path.Join(wd, "instance", p))
	}
	return out
}

// sqlitePath reads the file of a SQLAlchemy or dj-database-url URL: sqlite:///relative or sqlite:////absolute,
// also with a driver (sqlite+pysqlite://). An in-memory database has no file.
func sqlitePath(url string) (string, bool) {
	scheme, rest, ok := strings.Cut(strings.TrimSpace(url), "://")
	if !ok || scheme != "sqlite" && !strings.HasPrefix(scheme, "sqlite+") || !strings.HasPrefix(rest, "/") {
		return "", false
	}
	rest, _, _ = strings.Cut(rest, "?")
	p := rest[1:]
	if p == "" || p == ":memory:" {
		return "", false
	}
	return p, true
}

// existing returns the paths that are files in the component; a failure leaves none.
func existing(ctx context.Context, sys System, comp string, paths []string) []string {
	out, err := sys.Exec(ctx, comp, nil, append([]string{"sh", "-c", existingScript, "sh"}, paths...)...)
	if err != nil {
		return nil
	}
	return splitLines(out)
}

func keyValues(out string) map[string]string {
	kv := map[string]string{}
	for _, line := range splitLines(out) {
		if k, v, ok := strings.Cut(line, "="); ok {
			kv[k] = v
		}
	}
	return kv
}

// splitLines returns the non-empty lines of out, without surrounding spaces.
func splitLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

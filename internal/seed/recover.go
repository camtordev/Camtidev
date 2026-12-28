package seed

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// missingTable matches a command of data that ran before the tables were there, in the words of each engine and
	// of the libraries that wrap them (E-115).
	missingTable = regexp.MustCompile(`(?i)\b1146\b.*doesn't exist|Base table or view not found|SQLSTATE\[42P01\]|` +
		`relation "[^"]+" does not exist|no such table:|The table ` + "`" + `[^` + "`" + `]+` + "`" +
		` does not exist|UndefinedTable|\bP2021\b`)
	// cancelled matches Laravel when a command waits for the confirmation of production, which nobody gives, or
	// a command of the project that asks for the option by itself.
	cancelled = regexp.MustCompile(`Command (?:cancelled|canceled)|` +
		`(?i)\b(?:pass|use|add|with) (?:the )?["'\x60]?--force\b`)
	artisan   = regexp.MustCompile(`\bphp\s+artisan\s+\S`)
)

// recoverCommand repeats a command of data that failed only because it ran too soon or waited for a yes: after the
// migrations when a table is missing, and with --force when Laravel cancelled it. A command that works is never
// changed. It returns the result of the last try.
func (p *Preparer) recoverCommand(ctx context.Context, in Input, command, out string, err error) (string, error) {
	run := func(c string) (string, error) {
		return in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c", fromFolder(in.System, c))
	}
	migrated, forced := false, false
	for err != nil {
		switch {
		case !forced && cancelled.MatchString(out) && artisan.MatchString(command) &&
			!strings.Contains(command, "--force"):
			p.deps.Logger.InfoContext(ctx, "the command waited for a confirmation, trying with --force",
				"command", command)
			forced, command = true, command+" --force"
		case !migrated && missingTable.MatchString(out):
			migrate := migrationFor(in)
			if migrate == "" {
				return out, err
			}
			p.deps.Logger.InfoContext(ctx, "the command found no tables, migrating first", "command", command,
				"migrate", migrate)
			migrated = true
			// A migration that fails halfway has often created the tables that the command needs: it is tried too.
			if mout, merr := in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c", migrate); merr != nil {
				p.deps.Logger.WarnContext(ctx, "the migrations did not finish", "error", lastLine(mout, merr))
			}
		default:
			return out, err
		}
		out, err = run(command)
	}
	return out, err
}

// migrationFor returns the command that creates the tables of the project with its own migrations, or "" when Bunji
// does not know it. It is the same for the commands of config.yml and the ones of the adapters.
func migrationFor(in Input) string {
	framework := in.System.WebFramework()
	if ad, ok := adapters[framework]; ok && ad.migrate != "" {
		return ad.migrate
	}
	if command := schemaCommand(framework, webDir(in)); command != "" {
		return command
	}
	if schema, migrates := prismaSchema(in.SrcDir); schema != "" {
		return prismaMigrate(schema, migrates)
	}
	if usesSequelize(webDir(in)) {
		return "npx --no-install sequelize-cli db:migrate"
	}
	return ""
}

// prismaMigrate applies the migrations of a schema of Prisma or, without them, creates its tables from it.
func prismaMigrate(schema string, migrates bool) string {
	if migrates {
		return "npx --no-install prisma migrate deploy --schema '" + schema + "'"
	}
	// The option disappeared in Prisma 7, where the command no longer generates the client.
	return "npx --no-install prisma db push --skip-generate --schema '" + schema +
		"' || npx --no-install prisma db push --schema '" + schema + "'"
}

// sequelizeCLI matches the tool of the migrations of Sequelize in the dependencies of a project.
var sequelizeCLI = regexp.MustCompile(`"sequelize-cli"\s*:`)

// usesSequelize reports whether the project at dir migrates with Sequelize.
func usesSequelize(dir string) bool {
	if exists(filepath.Join(dir, ".sequelizerc")) {
		return true
	}
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	return err == nil && sequelizeCLI.Match(data) && exists(filepath.Join(dir, "migrations"))
}

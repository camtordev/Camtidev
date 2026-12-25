package cascade

import (
	"context"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// tooNewDatabase is what the clients of years ago say to a database of today: Laravel before 5.6 sets a mode that MySQL
// 8 took out, the first libraries of PostgreSQL do not know how it asks for a password, and Rails before 5 reads a
// column and sets a level that PostgreSQL 12 does not have.
var tooNewDatabase = regexp.MustCompile(`'sql_mode' can't be set to the value of 'NO_AUTO_CREATE_USER'|` +
	`SCRAM authentication requires libpq version 10|authentication method 10 not supported|` +
	`column d\.adsrc does not exist|invalid value for parameter "client_min_messages": "panic"`)

// useOlderDatabase gives the version of its time of the database to an application that only runs with it.
func (c Cascade) useOlderDatabase(ctx context.Context, rc *recipe.Recipe, log string) bool {
	if !tooNewDatabase.MatchString(log) || !olderDatabase(rc) {
		return false
	}
	c.logger().InfoContext(ctx, "the application needs an older version of its database")
	return true
}

// olderDatabase changes the database services of rc, and reports whether there was one to change.
func olderDatabase(rc *recipe.Recipe) bool {
	changed := false
	for i, s := range rc.Services {
		if old, ok := sandbox.OlderDatabase(s); ok {
			rc.Services[i], changed = old, true
		}
	}
	return changed
}

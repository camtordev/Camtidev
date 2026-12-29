package cascade

import (
	"context"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// skipMigrations keeps the image of Railpack from running the migrations of Laravel when it starts.
const skipMigrations = "RAILPACK_SKIP_MIGRATIONS"

// failedMigration matches the line of a migration of Laravel that failed: its name, dots, the time and FAIL, or its
// file in the trace of the error, which is all that is left of a long log.
var failedMigration = regexp.MustCompile(`(?m)\b\d{4}_\d{2}_\d{2}_\d{6}_\w+ .*\bFAIL\s*$|` +
	`^\s*\d+\s+database/migrations/\d{4}_\d{2}_\d{2}_\d{6}_\w+\.php:\d+\s*$`)

// leaveMigrations starts Laravel without its migrations, once, after one of them failed: the application would stop at
// every start, and no recipe can repair the code of a migration. The data stage runs them and names the one that is
// broken (CA-DAT-01.2). The cache goes to files, since its table does not exist yet.
func (c Cascade) leaveMigrations(ctx context.Context, rc *recipe.Recipe, log string) bool {
	if !failedMigration.MatchString(log) {
		return false
	}
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Framework != "laravel" || x.Env[skipMigrations] != "" {
			continue
		}
		c.logger().WarnContext(ctx, "a migration fails, starting without them", "component", x.Name)
		setVar(&x.Env, skipMigrations, "true")
		setVar(&x.Env, "CACHE_STORE", "file")
		setVar(&x.Env, "CACHE_DRIVER", "file")
		return true
	}
	return false
}

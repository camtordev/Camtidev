package cascade

import (
	"context"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// tableNotYet matches a query of PHP to a table that is not there.
var tableNotYet = regexp.MustCompile(`SQLSTATE\[(?:42S02|42P01)\]|no such table`)

// allowEarlyReads starts, once, a Laravel that stopped because it reads a table before its migrations create it.
func (c Cascade) allowEarlyReads(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	if f.Stage != sandbox.StageStart || !tableNotYet.MatchString(f.Log) {
		return false
	}
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Name != f.Component || x.Framework != "laravel" || x.Env[sandbox.EarlyReadsEnv] != "" {
			continue
		}
		c.logger().InfoContext(ctx, "the application reads a table before it exists, letting it find nothing",
			"component", x.Name)
		setVar(&x.Env, sandbox.EarlyReadsEnv, "1")
		return true
	}
	return false
}

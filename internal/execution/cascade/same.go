package cascade

import (
	"context"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// sameStarts counts the starts that would repeat one that failed with the same recipe (E-120). One is allowed, for
// the corrections that change what the sandbox does and not the recipe, as loading the SQL files of the project;
// after it, a start without a change is not tried: it would fail in the same way, minutes later.
type sameStarts struct{ times int }

// allow reports whether the cascade may start again after a correction that left rc as before.
func (s *sameStarts) allow(ctx context.Context, c Cascade, before, rc recipe.Recipe) bool {
	if !sameRecipe(before, rc) {
		return true
	}
	s.times++
	if s.times > 1 {
		c.logger().InfoContext(ctx, "the repair did not change the recipe: not starting the same again")
		return false
	}
	return true
}

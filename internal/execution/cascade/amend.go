package cascade

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Amend applies to rc the operations that a model proposed while the system was running, the same ones of the repair
// agent except write_recipe_file: the work directory of the execution is not open then. It returns the rejected ones,
// with the reason, and whether the recipe changed.
func Amend(rc recipe.Recipe, answered []json.RawMessage) (recipe.Recipe, []string, bool) {
	next := rc
	var rejected []string
	for _, op := range operations(answered) {
		var err error
		if next, err = applyOp(next, op); err != nil {
			rejected = append(rejected, fmt.Sprintf("%s: %v", op.Op, err))
		}
	}
	return next, rejected, !reflect.DeepEqual(rc, next)
}

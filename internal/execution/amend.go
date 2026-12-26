package execution

import (
	"encoding/json"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Amend applies operations of the repair agent to the recipe saved at path, for a later stage that finds that the
// system lacks something, such as an extension of PHP. It returns the operations that were rejected, with the reason,
// and whether the recipe changed; the system takes the change when its stage is revived.
func Amend(path string, operations []json.RawMessage) ([]string, bool, error) {
	rc, err := recipe.Load(path)
	if err != nil {
		return nil, false, err
	}
	next, rejected, changed := cascade.Amend(rc, operations)
	if !changed {
		return rejected, false, nil
	}
	return rejected, true, recipe.Save(path, next)
}

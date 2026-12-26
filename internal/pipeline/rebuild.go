package pipeline

import "errors"

// ErrRebuild is the error with which a stage asks for what the earlier ones left running to be built again, because it
// changed an artifact from which they start, such as the recipe of the system. The earlier stages that implement
// Reviver are revived, and the stage runs again.
var ErrRebuild = errors.New("pipeline: the running system must be built again")

// maxRebuilds bounds the rebuilds of one run: a stage that asks for more fails.
const maxRebuilds = 5

// rebuild prepares the tracker to revive every earlier stage, and reports whether one more rebuild is allowed.
func (o *Orchestrator) rebuild(t *tracker, i int) bool {
	if t.rebuilds == maxRebuilds {
		return false
	}
	t.rebuilds++
	t.revivable = nil
	for j, s := range o.stages[:i] {
		if _, ok := s.(Reviver); ok {
			t.revivable = append(t.revivable, j)
		}
	}
	return true
}

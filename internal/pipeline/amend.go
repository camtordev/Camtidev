package pipeline

import (
	"context"
	"fmt"
	"slices"
)

// Amender is a stage that may rewrite, while it runs, an artifact of an earlier stage, such as the answers of the dev
// in the recipe. The manifest of the earlier stage takes the new content, so the stages after this one read it
// instead of failing with "content absent or changed".
type Amender interface {
	// Amends returns the artifacts of earlier stages that the stage may rewrite.
	Amends() []ArtifactRef
}

// keepAmended records what s rewrote of the earlier stages and returns the inputs of s as they are now. The stages in
// between recorded the old content, so a later run executes them again with the new one.
func (o *Orchestrator) keepAmended(ctx context.Context, s Stage, inputs []ArtifactRecord) ([]ArtifactRecord, error) {
	a, ok := s.(Amender)
	if !ok {
		return inputs, nil
	}
	for _, ref := range a.Amends() {
		i := slices.IndexFunc(o.stages, func(x Stage) bool { return x.Name() == ref.Stage })
		if i < 0 {
			continue
		}
		if err := o.ws.refreshOutputs(ctx, o.stages[i]); err != nil {
			return nil, fmt.Errorf("stage %q: keep what it changed of %q: %w", s.Name(), ref.Stage, err)
		}
	}
	return o.ws.resolveInputs(ctx, s.Inputs())
}

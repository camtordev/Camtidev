package introspect

import (
	"context"
	"fmt"
	"slices"
)

// DeclaredFields adds to res the fields and rules that the script of each component with one reads from its code, in
// the running application. The routes are already there, so a failure is only logged.
func (in *Introspector) DeclaredFields(ctx context.Context, comps []Component, res *Result) error {
	for _, c := range comps {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("introspect: %w", err)
		}
		spec := in.specs[c.Framework]
		if spec.FieldsScript == "" {
			continue
		}
		text, err := in.exec.Exec(ctx, c.Name, nil, append(slices.Clone(spec.FieldsCommand), spec.FieldsScript)...)
		if err != nil {
			in.logger.WarnContext(ctx, "fields of the code not read", "component", c.Name, "error", err)
			continue
		}
		facts, outs, err := in.fields(text, c.Name)
		if err != nil {
			in.logger.WarnContext(ctx, "fields of the code not read", "component", c.Name, "error", err)
			continue
		}
		in.logger.InfoContext(ctx, "fields of the code read", "component", c.Name, "facts", len(facts))
		res.Facts = append(res.Facts, facts...)
		res.Outputs = append(res.Outputs, outs...)
	}
	return nil
}

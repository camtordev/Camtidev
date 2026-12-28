package cascade

import (
	"context"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// maxImprovements is how many changes are tried for a system that started with its pages broken.
const maxImprovements = 2

// improve looks for a change that repairs a system that started but whose home page and login answer with errors of
// the server, which is up only in name. The candidates are the ones of a failed start, read from its log, and only
// the answer of the pages decides: the first that makes them better stays. Without one the system goes on as it was,
// since it may lack only the data that comes later.
func (c Cascade) improve(ctx context.Context, in Input, res *Result) error {
	run := res.Running
	if run == nil || run.HealthPath != sandbox.UnknownPath || run.Log == "" {
		return nil
	}
	first := res.Recipe.Clone()
	first.Health.Path = recipe.DefaultHealthPath
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: first.WebName(), Log: run.Log}
	f = blame(first, f)
	tried := map[string]bool{}
	for range maxImprovements {
		offered := candidates(first, f, in.Target.SrcDir, func(id string) bool { return tried[id] })
		if len(offered) == 0 {
			break
		}
		x := offered[0]
		tried[x.ID] = true
		next, err := applyCandidate(first, x)
		if err != nil {
			continue
		}
		better, err := c.restart(ctx, in, next, res)
		if err != nil {
			return err
		}
		c.logger().InfoContext(ctx, "a change for the pages that fail", "candidate", x.ID, "better", better)
		if better {
			return nil
		}
	}
	if len(tried) == 0 {
		return nil
	}
	c.stop(ctx, in, first)
	return c.start(ctx, in, first, string(recipe.MethodRailpack), res)
}

// restart starts rc instead of what runs, and reports whether its pages answer now. Only a failure of the machine is
// an error.
func (c Cascade) restart(ctx context.Context, in Input, rc recipe.Recipe, res *Result) (bool, error) {
	c.stop(ctx, in, rc)
	if err := c.start(ctx, in, rc, string(recipe.MethodRailpack), res); err != nil {
		if _, ok := repairable(err); !ok {
			return false, err
		}
		return false, nil
	}
	return res.Running.HealthPath != sandbox.UnknownPath, nil
}

func (c Cascade) stop(ctx context.Context, in Input, rc recipe.Recipe) {
	if err := c.Launcher.Down(ctx, in.Target, rc); err != nil {
		c.logger().WarnContext(ctx, "cleanup before another start", "error", err)
	}
}

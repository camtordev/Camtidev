package cascade

import (
	"context"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// maxImprovements is how many changes are tried for a system that started with its pages broken.
const maxImprovements = 2

// errorLines matches the lines of a log that tell of a failure.
var errorLines = regexp.MustCompile(`(?i)error|exception|unhandled|fatal`)

// improve repairs a system that started, since to answer is not to work: first its pages, when they all fail, and
// then the variables that its log says it lacks.
func (c Cascade) improve(ctx context.Context, in Input, res *Result) error {
	if res.Running != nil && res.Running.HealthPath == sandbox.UnknownPath && res.Running.Log != "" {
		if err := c.repairPages(ctx, in, res); err != nil {
			return err
		}
	}
	return c.giveAsked(ctx, in, res)
}

// repairPages looks for a change that makes the home page or the login answer. The candidates are the ones of a failed
// start, read from its log, and only the answer of the pages decides: the first that makes them better stays. Without
// one the system goes on as it was, since it may lack only the data that comes later.
func (c Cascade) repairPages(ctx context.Context, in Input, res *Result) error {
	first := res.Recipe.Clone()
	first.Health.Path = recipe.DefaultHealthPath
	f := startOf(first, res.Running.Log)
	tried := map[string]bool{}
	for range maxImprovements {
		offered := candidates(first, f, in.Target.SrcDir, func(id string) bool { return tried[id] })
		if len(offered) == 0 {
			break
		}
		tried[offered[0].ID] = true
		better, err := c.try(ctx, in, first, offered[0], res)
		if err != nil || better {
			return err
		}
	}
	if len(tried) == 0 {
		return nil
	}
	return c.goBack(ctx, in, first, res)
}

// giveAsked gives a value to the variables that a system that runs asks for in the errors of its log: its pages answer,
// but the part that needs them, often the login, does not work (Health-Care).
func (c Cascade) giveAsked(ctx context.Context, in Input, res *Result) error {
	for range maxImprovements {
		if res.Running == nil {
			return nil
		}
		var said []string
		for line := range strings.Lines(res.Running.Log) {
			if errorLines.MatchString(line) {
				said = append(said, line)
			}
		}
		before := res.Recipe.Clone()
		f := startOf(before, strings.Join(said, ""))
		x, ok := before.Component(f.Component)
		if !ok {
			return nil
		}
		offered := variableCandidates(before, f, x, "")
		if len(offered) == 0 {
			return nil
		}
		started, err := c.try(ctx, in, before, offered[0], res)
		if err != nil {
			return err
		}
		if !started {
			return c.goBack(ctx, in, before, res)
		}
	}
	return nil
}

func startOf(rc recipe.Recipe, log string) *sandbox.Failure {
	return blame(rc, &sandbox.Failure{Stage: sandbox.StageStart, Component: rc.WebName(), Log: log})
}

// try starts rc with a candidate, and reports whether its pages answer.
func (c Cascade) try(ctx context.Context, in Input, rc recipe.Recipe, x Candidate, res *Result) (bool, error) {
	next, err := applyCandidate(rc, x)
	if err != nil {
		return false, nil
	}
	better, err := c.restart(ctx, in, next, res)
	if err == nil {
		c.logger().InfoContext(ctx, "a change for a system that runs", "candidate", x.ID, "answers", better)
	}
	return better, err
}

func (c Cascade) goBack(ctx context.Context, in Input, rc recipe.Recipe, res *Result) error {
	c.stop(ctx, in, rc)
	return c.start(ctx, in, rc, string(recipe.MethodRailpack), res)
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

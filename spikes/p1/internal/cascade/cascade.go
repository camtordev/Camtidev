// Package cascade runs the P1 build cascade: saved recipe, compose or devcontainer, Railpack,
// repair agent and assisted flow (ADR-007).
//
// Throwaway P1 code: nothing here moves to the product without going through a story.
package cascade

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/camtidev/spikes/p1/internal/assist"
	"github.com/camtordev/camtidev/spikes/p1/internal/detect"
	"github.com/camtordev/camtidev/spikes/p1/internal/railpack"
	"github.com/camtordev/camtidev/spikes/p1/internal/recipe"
	"github.com/camtordev/camtidev/spikes/p1/internal/sandbox"
)

// Repairer proposes a corrected recipe from a failure. It may only change the recipe, never the
// project source (CA-EJE-03.3).
type Repairer interface {
	Repair(ctx context.Context, rc recipe.Recipe, failure string, srcDir string) (recipe.Recipe, Usage, error)
}

// Usage counts LLM tokens.
type Usage struct {
	Input  int `json:"input"`
	Output int `json:"output"`
}

// Attempt records one step of the cascade.
type Attempt struct {
	Method string `json:"method"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// Outcome is what P1 reports per project.
type Outcome struct {
	Method      string            `json:"method"`
	Attempts    []Attempt         `json:"attempts"`
	Iterations  int               `json:"repairIterations"`
	Questions   []assist.Question `json:"questions"`
	Tokens      Usage             `json:"tokens"`
	Duration    string            `json:"duration"`
	HealthURL   string            `json:"healthUrl,omitempty"`
	RecipePath  string            `json:"recipePath,omitempty"`
	Up          bool              `json:"up"`
	UsedLLM     bool              `json:"usedLlm"`
	RecipeReuse bool              `json:"recipeReused"`
}

// Cascade holds the dependencies of one run.
type Cascade struct {
	Log           *slog.Logger
	Railpack      railpack.Builder
	Repairer      Repairer // nil when no LLM key is configured
	Asker         *assist.Asker
	MaxIterations int
}

// Run starts the materialized project at src and returns the outcome.
func (c Cascade) Run(ctx context.Context, src, workDir, key string) (Outcome, error) {
	start := time.Now()
	out := Outcome{}
	recipePath := filepath.Join(workDir, "recipe.yml")
	lock, err := recipe.LockHash(src)
	if err != nil {
		return out, err
	}
	runner := sandbox.Runner{Project: "camtidev-p1-" + key, WorkDir: workDir, SrcDir: src,
		SeedProxy: c.Railpack.Env.Proxy, SeedCA: c.Railpack.Env.CABundle}

	if rc, err := recipe.Load(recipePath, lock); err == nil {
		out.RecipeReuse = true
		// Rebuild components so the recipe works on a machine without the cached images.
		if failure := c.buildAll(ctx, rc, src); failure != "" {
			return c.finish(out, rc, recipePath, start, fmt.Errorf("rebuild from recipe: %s", tail(failure, 2000)))
		}
		err = c.start(ctx, runner, rc, "recipe", &out)
		return c.finish(out, rc, recipePath, start, err)
	} else if !errors.Is(err, recipe.ErrStale) {
		c.Log.Info("no reusable recipe", "reason", err)
	}

	rep, err := detect.Detect(src)
	if err != nil {
		return out, fmt.Errorf("detect stack: %w", err)
	}
	c.Log.Info("stack detected", "components", len(rep.Components), "containers", rep.Containers)
	if rc, ok := composeRecipe(rep, key); ok {
		rc.LockHash = lock
		if err := c.start(ctx, runner, rc, "compose", &out); err == nil {
			return c.finish(out, rc, recipePath, start, nil)
		}
		_ = runner.Down(ctx, rc)
	}
	rc, err := draftRailpack(rep, src, key, c.Asker)
	out.Questions = c.Asker.Asked
	if err != nil {
		return c.finish(out, rc, recipePath, start, err)
	}
	rc.LockHash = lock
	err = c.buildAndStart(ctx, runner, &rc, src, workDir, &out)
	out.Questions = c.Asker.Asked
	return c.finish(out, rc, recipePath, start, err)
}

func composeRecipe(rep detect.Report, key string) (recipe.Recipe, bool) {
	for _, f := range rep.Containers {
		if filepath.Ext(f) == ".yml" || filepath.Ext(f) == ".yaml" {
			return recipe.Recipe{Key: key, Method: recipe.MethodCompose, ComposeFile: f,
				Health: recipe.Health{Path: "/", TimeoutSec: 120}}, true
		}
	}
	return recipe.Recipe{}, false
}

// buildAndStart builds with Railpack and starts; on failure it loops through the repair agent.
func (c Cascade) buildAndStart(ctx context.Context, runner sandbox.Runner, rc *recipe.Recipe, src, workDir string,
	out *Outcome) error {
	for iteration := 0; ; iteration++ {
		failure := c.buildAll(ctx, *rc, src)
		if failure == "" {
			if err := c.start(ctx, runner, *rc, "railpack", out); err == nil {
				return nil
			} else {
				failure = err.Error() + "\n" + runner.Logs(ctx, *rc)
				_ = runner.Down(ctx, *rc)
			}
		}
		if c.Repairer == nil || iteration >= c.MaxIterations {
			if retry, err := c.askBuildEnv(rc, failure); err != nil || !retry {
				return fmt.Errorf("cascade exhausted after %d repair iterations: %s", iteration, tail(failure, 2000))
			}
			continue
		}
		out.UsedLLM = true
		out.Iterations++
		next, usage, err := c.Repairer.Repair(ctx, *rc, failure, src)
		out.Tokens.Input += usage.Input
		out.Tokens.Output += usage.Output
		out.Attempts = append(out.Attempts, Attempt{Method: "repair", OK: err == nil, Error: errString(err)})
		if err != nil {
			return fmt.Errorf("repair agent: %w", err)
		}
		*rc = next
	}
}

func (c Cascade) buildAll(ctx context.Context, rc recipe.Recipe, src string) string {
	for _, comp := range rc.Components {
		if comp.Method != recipe.MethodRailpack {
			continue
		}
		res, err := c.Railpack.Build(ctx, filepath.Join(src, comp.Path), comp.Image, comp.RailpackEnv)
		if err != nil {
			return fmt.Sprintf("build %s: %v\n%s", comp.Name, err, tail(res.Log, 4000))
		}
	}
	return ""
}

func (c Cascade) start(ctx context.Context, runner sandbox.Runner, rc recipe.Recipe, method string,
	out *Outcome) error {
	url, err := runner.Up(ctx, rc)
	out.Attempts = append(out.Attempts, Attempt{Method: method, OK: err == nil, Error: errString(err)})
	if err != nil {
		c.Log.Warn("start failed", "method", method, "error", err)
		return err
	}
	out.Method = method
	out.HealthURL = url
	out.Up = true
	return nil
}

func (c Cascade) finish(out Outcome, rc recipe.Recipe, path string, start time.Time, err error) (Outcome, error) {
	out.Duration = time.Since(start).Round(time.Second).String()
	if err != nil {
		return out, err
	}
	if !out.RecipeReuse {
		if err := recipe.Save(path, rc); err != nil {
			return out, err
		}
	}
	out.RecipePath = path
	return out, nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// askBuildEnv is the assisted-flow fallback for a failed build: it shows the error and asks the dev for
// Railpack variables (YAML map per component, or "none"). It returns true when there is something to retry.
func (c Cascade) askBuildEnv(rc *recipe.Recipe, failure string) (bool, error) {
	name := rc.Health.Component // a start failure is attributed to the component under health check
	stage := "El arranque"
	if strings.HasPrefix(failure, "build ") {
		name = strings.SplitN(strings.TrimPrefix(failure, "build "), ":", 2)[0]
		stage = "La construcción"
	}
	id := "railpack.env." + name
	if _, asked := rc.Answers[id]; asked {
		return false, nil
	}
	answer, err := c.Asker.Ask(assist.Question{ID: id,
		Text: fmt.Sprintf("%s de %s falló. ¿Qué variables de Railpack necesita? "+
			"Responde con un mapa YAML (VARIABLE: valor) o con 'none'.", stage, name),
		Reason: lastLine(failure)})
	if err != nil {
		return false, err
	}
	rc.Answers[id] = answer
	if strings.TrimSpace(answer) == "none" {
		return false, nil
	}
	vars := map[string]string{}
	if err := yaml.Unmarshal([]byte(answer), &vars); err != nil {
		return false, fmt.Errorf("answer %s is not a YAML map: %w", id, err)
	}
	for i := range rc.Components {
		if rc.Components[i].Name == name {
			if rc.Components[i].RailpackEnv == nil {
				rc.Components[i].RailpackEnv = map[string]string{}
			}
			for k, v := range vars {
				rc.Components[i].RailpackEnv[k] = v
			}
		}
	}
	return true, nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "-") {
			return l
		}
	}
	return ""
}

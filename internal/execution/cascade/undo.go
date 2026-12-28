package cascade

import (
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// guidedStep is the recipe and the failure from which the last candidate of a project was tried.
type guidedStep struct {
	before  recipe.Recipe
	failure *sandbox.Failure
}

// noPackage matches a system package that does not exist.
var noPackage = regexp.MustCompile(`Unable to locate package|has no installation candidate`)

// Undo returns the recipe and the failure from before the last candidate of the Guide when it made things worse: the
// build fails where the start did, or a package does not exist. Left in the recipe, it would stop every later attempt.
func (g *Guide) Undo(project string, rc recipe.Recipe, f *sandbox.Failure) (recipe.Recipe, *sandbox.Failure) {
	if g == nil {
		return rc, f
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	step, ok := g.last[project]
	delete(g.last, project)
	worse := ok && (f.Stage != sandbox.StageStart && step.failure.Stage == sandbox.StageStart ||
		noPackage.MatchString(f.Log))
	if !worse {
		return rc, f
	}
	return step.before, step.failure
}

func (g *Guide) keep(project string, s guidedStep) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.last[project] = s
}

package explore

import (
	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/pipeline"
)

// declared returns an input with the routes of the RouteFacts: the ones to visit, the ones with a parameter and the
// panels of the framework, left for later.
func (s *Stage) declared(env pipeline.StageEnv) (Input, error) {
	var facts []analysis.Fact
	for _, ref := range s.opts.RouteFacts {
		got, err := analysis.ReadFacts(env.InputPath(ref))
		if err != nil {
			return Input{}, err
		}
		facts = append(facts, got...)
	}
	return Input{Routes: analysis.DeclaredPaths(facts), Patterns: analysis.DeclaredPatterns(facts),
		Later: analysis.AdminPaths(facts), CheckGuests: true, SignUp: true}, nil
}

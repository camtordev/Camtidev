package explore

import (
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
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
	listed := slices.ContainsFunc(facts, func(f analysis.Fact) bool {
		return f.Origin == model.OriginIntrospection && strings.HasPrefix(f.Subject, analysis.RoutePrefix)
	})
	return Input{Routes: analysis.DeclaredPaths(facts), Patterns: analysis.DeclaredPatterns(facts), AllRoutes: listed,
		Later: analysis.AdminPaths(facts), CheckGuests: true, SignUp: true}, nil
}

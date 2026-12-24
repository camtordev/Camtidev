package analysis

import (
	"context"

	"github.com/camtordev/bunji/internal/analysis/ginguard"
	"github.com/camtordev/bunji/internal/model"
)

// Frameworks whose code is read as a whole.
const frameworkGin = "gin"

// codeFacts returns what no single file says, so that the declarative adapters cannot: which middleware reaches each
// route of a Gin application.
func codeFacts(ctx context.Context, dir string, stack StackReport) ([]Fact, error) {
	var claims []model.Claim
	for _, c := range stack.Components {
		if c.Framework != frameworkGin {
			continue
		}
		found, err := ginguard.Scan(ctx, dir, c.Path)
		if err != nil {
			return nil, err
		}
		claims = append(claims, found...)
	}
	facts := make([]Fact, 0, len(claims))
	for _, c := range claims {
		facts = append(facts, Fact{Subject: c.Subject, Predicate: c.Predicate, Value: c.Value, Origin: c.Origin,
			Evidence: c.Evidence})
	}
	return facts, nil
}

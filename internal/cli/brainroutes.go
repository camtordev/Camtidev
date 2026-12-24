package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/review"
)

// brainModel is the published model with the routes that only the code declares. The review leaves them out of the
// replica, since nobody saw them work, but a question about the system may be about them (the page of a password reset
// link, an endpoint of an API), so the brain has them, marked as not explored.
func brainModel(ctx context.Context, env pipeline.StageEnv) (*model.Model, error) {
	store, err := model.NewStore()
	if err != nil {
		return nil, err
	}
	pub, err := store.Load(ctx, env.InputPath(publishedArtifact()))
	if err != nil {
		return nil, fmt.Errorf("cli: brain: load published model: %w", err)
	}
	full, err := store.Load(ctx, filepath.Dir(env.InputPath(modelArtifact(model.ManifestFileName))))
	if err != nil {
		return nil, fmt.Errorf("cli: brain: load model: %w", err)
	}
	var rep review.Report
	if err := readJSONFile(env.InputPath(reviewReportArtifact()), &rep); err != nil {
		return nil, err
	}
	return withCodeRoutes(pub, full, rep.Withheld), nil
}

// withCodeRoutes adds to pub the hidden screens of full that are not withheld, with their facts and evidence. They are
// the ones a browser opens (GET); a system without any element on its pages is an API, and all its endpoints count.
func withCodeRoutes(pub, full *model.Model, withheld []string) *model.Model {
	out := *pub
	facts := map[string]bool{}
	for _, s := range full.Screens {
		if s.Visibility != model.VisibilityHidden || slices.Contains(withheld, s.ID) ||
			(s.Method != "GET" && len(pub.Elements) > 0) {
			continue
		}
		out.Screens = append(slices.Clip(out.Screens), s)
		for _, id := range s.Facts {
			facts[id] = true
		}
	}
	evidence := map[string]bool{}
	for _, f := range full.Facts {
		if facts[f.ID] {
			out.Facts = append(slices.Clip(out.Facts), f)
			for _, id := range f.Evidence {
				evidence[id] = true
			}
		}
	}
	for _, e := range pub.Evidence {
		delete(evidence, e.ID)
	}
	for _, e := range full.Evidence {
		if evidence[e.ID] {
			out.Evidence = append(slices.Clip(out.Evidence), e)
		}
	}
	return &out
}

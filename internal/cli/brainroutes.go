package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/camtordev/bunji/internal/brain"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/review"
)

// brainModel is the published model with the routes that only the code declares. The review leaves them out of the
// replica, since nobody saw them work, but a question about the system may be about them (the page of a password reset
// link, an endpoint of an API), so the brain has them, marked as not explored.
func brainModel(ctx context.Context, env pipeline.StageEnv, exclude []string) (*model.Model, map[string]bool, error) {
	store, err := model.NewStore()
	if err != nil {
		return nil, nil, err
	}
	pub, err := store.Load(ctx, env.InputPath(publishedArtifact()))
	if err != nil {
		return nil, nil, fmt.Errorf("cli: brain: load published model: %w", err)
	}
	full, err := store.Load(ctx, filepath.Dir(env.InputPath(modelArtifact(model.ManifestFileName))))
	if err != nil {
		return nil, nil, fmt.Errorf("cli: brain: load model: %w", err)
	}
	var rep review.Report
	if err := readJSONFile(env.InputPath(reviewReportArtifact()), &rep); err != nil {
		return nil, nil, err
	}
	private := privateRoutes(full, rep.Withheld, exclude)
	return withCodeRoutes(pub, full, rep.Failed, private), private, nil
}

// privateRoutes returns the routes, normalized, that the dev hid or excluded, whatever their method.
func privateRoutes(full *model.Model, withheld, exclude []string) map[string]bool {
	private := map[string]bool{}
	for _, s := range full.Screens {
		if slices.Contains(withheld, s.ID) || explore.Excluded(exclude, s.Route) {
			private[brain.NormalizeRoute(s.Route)] = true
		}
	}
	return private
}

// withCodeRoutes adds to pub the hidden screens of full that only the code declares, with their facts and evidence.
// They are the ones a browser opens (GET); a system without any element on its pages is an API, and all its endpoints
// count. A page that failed is there too, with its status. What the dev hid or excluded is left out by route,
// whatever the method that the code declares.
func withCodeRoutes(pub, full *model.Model, failed []string, private map[string]bool) *model.Model {
	out := *pub
	added, facts := map[string]bool{}, map[string]bool{}
	for _, s := range full.Screens {
		page := s.Method == "GET" || len(pub.Elements) == 0
		unseen := s.Visibility == model.VisibilityHidden || slices.Contains(failed, s.ID)
		if unseen && page && !private[brain.NormalizeRoute(s.Route)] {
			out.Screens = append(slices.Clip(out.Screens), s)
			added[s.ID] = true
			mark(facts, s.Facts)
		}
	}
	for _, s := range full.States { // a page that failed was seen: its name and its state say it
		if added[s.Screen] {
			out.States = append(slices.Clip(out.States), s)
		}
	}
	addFields(&out, full, added, facts)
	addProof(&out, full, facts)
	return &out
}

// addFields adds to out the fields of the screens in the set with their rules, and marks their facts.
func addFields(out, full *model.Model, screens, facts map[string]bool) {
	fields := map[string]bool{}
	for _, f := range full.Fields {
		if screens[f.Screen] {
			fields[f.ID] = true
			out.Fields = append(slices.Clip(out.Fields), f)
			mark(facts, f.Facts)
		}
	}
	for _, r := range full.Rules {
		if fields[r.Field] {
			out.Rules = append(slices.Clip(out.Rules), r)
			mark(facts, r.Facts)
		}
	}
}

// addProof adds to out the facts of full in the set, with the evidence that out does not have yet.
func addProof(out, full *model.Model, facts map[string]bool) {
	evidence := map[string]bool{}
	for _, f := range full.Facts {
		if facts[f.ID] {
			out.Facts = append(slices.Clip(out.Facts), f)
			mark(evidence, f.Evidence)
		}
	}
	for _, e := range out.Evidence {
		delete(evidence, e.ID)
	}
	for _, e := range full.Evidence {
		if evidence[e.ID] {
			out.Evidence = append(slices.Clip(out.Evidence), e)
		}
	}
}

func mark(set map[string]bool, ids []string) {
	for _, id := range ids {
		set[id] = true
	}
}

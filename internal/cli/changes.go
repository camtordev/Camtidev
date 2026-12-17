package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/review"
)

// changesArtifact is review/changes.json, the changes since the previous analysis (HU-REG-04). The plan puts
// it in regen/, but the regen stage runs before the model exists, so the review stage writes it.
func changesArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: reviewStageName, Name: regen.ChangesFileName,
		FormatVersion: regen.ChangesFormatVersion}
}

// changes writes review/changes.json and returns its items as pending items. Without a previous model the
// report is empty.
func (s reviewStage) changes(ctx context.Context, env pipeline.StageEnv, m *model.Model) ([]review.Item, error) {
	if !s.regen {
		return nil, nil
	}
	c := regen.Changes{FormatVersion: regen.ChangesFormatVersion, Items: []regen.ModelChange{}}
	prevDir := env.InputPath(regen.PreviousArtifact())
	if _, err := os.Stat(filepath.Join(prevDir, model.ManifestFileName)); err == nil {
		store, err := model.NewStore()
		if err != nil {
			return nil, err
		}
		prev, err := store.Load(ctx, prevDir)
		if err != nil {
			return nil, err
		}
		plan, err := readPlan(env.InputPath(regen.PlanArtifact()))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if c, err = regen.Diff(plan.Previous, prev, m); err != nil {
			return nil, err
		}
	}
	if err := regen.WriteChanges(env.OutputPath(regen.ChangesFileName), c); err != nil {
		return nil, err
	}
	return changeItems(&c), nil
}

// changeItems are the pending items of the changes (CA-REG-04.2).
func changeItems(c *regen.Changes) []review.Item {
	if c == nil {
		return nil
	}
	items := make([]review.Item, 0, len(c.Items))
	for _, it := range c.Items {
		items = append(items, review.NewItem(review.KindModelChange, it.ID,
			string(it.Kind)+" "+it.Collection+": "+it.Label))
	}
	return items
}

// readChanges reads review/changes.json of a workspace; nil when the run wrote none.
func readChanges(workspace string) *regen.Changes {
	c, err := regen.ReadChanges(filepath.Join(workspace, reviewStageName, regen.ChangesFileName))
	if err != nil {
		return nil
	}
	return &c
}

// printChanges adds the summary of the changes since the previous analysis: added, removed and modified
// screens, fields, rules and flows (CA-REG-04.1). Nothing when there was no previous analysis.
func (a *App) printChanges(text *lines, lang string, c *regen.Changes) {
	if c == nil || c.Previous == "" {
		return
	}
	if len(c.Items) == 0 {
		text.add("%s", a.tr.T(lang, keyChangesNone, c.Previous))
		return
	}
	text.add("%s", a.tr.T(lang, keyChangesTitle, c.Previous, len(c.Items)))
	for _, col := range []string{regen.CollectionScreens, regen.CollectionFields, regen.CollectionRules,
		regen.CollectionFlows} {
		added, removed := c.Count(col, model.ChangeAdded), c.Count(col, model.ChangeRemoved)
		modified := c.Count(col, model.ChangeModified)
		if added+removed+modified > 0 {
			text.add("  %s", a.tr.T(lang, keyChangesLine, a.tr.T(lang, keyChangesPrefix+col), added, removed,
				modified))
		}
	}
}

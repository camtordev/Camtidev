package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/review"
	"github.com/camtordev/bunji/internal/seed"
)

// Names of the review stage and of its artifacts.
const (
	reviewStageName  = "review"
	publishedDirName = "published"
	pendingFileName  = "pending.json"
	reviewReportName = "report.json"
)

// publishedArtifact is review/published, the model the client sees: the replica and the package read it.
func publishedArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: reviewStageName, Name: publishedDirName, FormatVersion: 1}
}

// pendingArtifact is review/pending.json, what the dev should look at before packaging (HU-REV-03).
func pendingArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: reviewStageName, Name: pendingFileName, FormatVersion: 1}
}

func modelArtifact(name string) pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: modelStageName, Name: name, FormatVersion: 1}
}

// reviewStage applies .bunji/review.yml to the model and writes the published model (HU-REV-01 to 05).
// It runs on every run because the dev edits the decisions outside the pipeline (HU-REG-03).
type reviewStage struct {
	// decisions is the review.yml of the repository of the dev; empty reads the one of the source copy.
	decisions string
	// lang is the language of the messages of the dev.
	lang string
	// standalone keeps a fully reused run from starting the system; false when the system must stay up.
	standalone bool
	// regen compares the model with the one of the previous analysis, in regen/previous, writes
	// review/changes.json and adds the changes to the pending items (HU-REG-04).
	regen bool
}

var (
	_ pipeline.Stage      = reviewStage{}
	_ pipeline.Refresher  = reviewStage{}
	_ pipeline.Standalone = reviewStage{}
)

func (reviewStage) Name() string { return reviewStageName }

// Refresh makes the stage reapply the decisions on every run.
func (reviewStage) Refresh() bool { return true }

// Standalone keeps a run with nothing else to do from starting the system: the stage reads only artifacts
// (HU-REG-01). With --keep-running the reused system is started, so it can be served.
func (s reviewStage) Standalone() bool { return s.standalone }

func (s reviewStage) Inputs() []pipeline.ArtifactRef {
	in := []pipeline.ArtifactRef{ingest.SourceArtifact(), modelArtifact(model.ManifestFileName),
		modelArtifact(model.EvidenceDirName), modelArtifact(model.EvidenceIndexFileName), explore.ReportArtifact(),
		execution.PendingArtifact()}
	if s.regen {
		in = append(in, regen.PlanArtifact(), regen.PreviousArtifact())
	}
	return in
}

func (s reviewStage) Outputs() []pipeline.ArtifactRef {
	out := []pipeline.ArtifactRef{publishedArtifact(), pendingArtifact(),
		reviewReportArtifact()}
	if s.regen {
		out = append(out, changesArtifact())
	}
	return out
}

// Run writes review/published (model, blocked.json, evidence of what is left), pending.json and report.json.
func (s reviewStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	modelDir := filepath.Dir(env.InputPath(modelArtifact(model.ManifestFileName)))
	path := s.decisions
	if path == "" {
		path = review.Path(env.InputPath(ingest.SourceArtifact()))
	}
	in, err := loadReviewInput(ctx, modelDir, path)
	if err != nil {
		return err
	}
	extra, err := extraPending(env.InputPath(explore.ReportArtifact()), env.InputPath(execution.PendingArtifact()))
	if err != nil {
		return err
	}
	changed, err := s.changes(ctx, env, in.model)
	if err != nil {
		return err
	}
	extra = append(extra, changed...)
	applier := review.Applier{Lang: s.lang}
	pub, rep, err := applier.Apply(*in.model, in.decisions)
	if err != nil {
		return err
	}
	doubts, err := doubtsOf(env.InputPath(explore.ReportArtifact()), pub)
	if err != nil {
		return err
	}
	failed, err := failedSeeder(env.Workspace.ArtifactPath(pipeline.ArtifactRef{Stage: seed.StageName,
		Name: seed.ReportFile}))
	if err != nil {
		return err
	}
	doubts = append(failed, doubts...)
	for _, d := range doubts {
		env.Logger.WarnContext(ctx, "doubt about the analysis", "kind", d.Kind, "subject", d.Subject,
			"detail", d.Detail)
	}
	items, err := applier.Pending(*in.model, in.decisions, append(extra, doubts...))
	if err != nil {
		return err
	}
	out := env.OutputPath(publishedDirName)
	if err := savePublished(ctx, modelDir, out, &pub, rep.Blocked); err != nil {
		return err
	}
	if err := writeFile(env.OutputPath(pendingFileName), pendingFile{FormatVersion: 1, Items: items}); err != nil {
		return err
	}
	env.Logger.InfoContext(ctx, "review applied", "decisions", path, "hidden", len(rep.Hidden),
		"pending", len(items), "undecided", len(review.Undecided(items)))
	return writeFile(env.OutputPath(reviewReportName), rep)
}

// pendingFile is review/pending.json.
type pendingFile struct {
	FormatVersion int           `json:"formatVersion"`
	Items         []review.Item `json:"items"`
}

// reviewInput is the model of the run with the decisions of the dev.
type reviewInput struct {
	model     *model.Model
	decisions review.Decisions
}

func loadReviewInput(ctx context.Context, modelDir, decisions string) (reviewInput, error) {
	store, err := model.NewStore()
	if err != nil {
		return reviewInput{}, err
	}
	m, err := store.Load(ctx, modelDir)
	if err != nil {
		return reviewInput{}, err
	}
	d, err := review.Load(decisions)
	if err != nil {
		return reviewInput{}, err
	}
	return reviewInput{model: m, decisions: d}, nil
}

// extraPending reads the pending items of other stages: the routes no link reaches (explore) and the
// replaced API origins and undeclared processes (execution). A missing file adds nothing.
func extraPending(exploreReport, execPending string) ([]review.Item, error) {
	var items []review.Item
	var rep explore.Report
	if err := readJSONFile(exploreReport, &rep); err != nil {
		return nil, err
	}
	for _, r := range rep.Routes {
		if r.Status == explore.StatusUnreachable {
			items = append(items, review.NewItem(review.KindScreenUnreachable, r.Route, r.Sample))
		}
	}
	var exec []execution.PendingItem
	if err := readJSONFile(execPending, &exec); err != nil {
		return nil, err
	}
	for _, p := range exec {
		detail := p.Detail
		if detail == "" {
			detail = p.Hint
		}
		subject := p.Component
		if p.Detail != "" {
			subject += " " + p.Detail
		}
		items = append(items, review.NewItem(p.Type, subject, detail))
	}
	return items, nil
}

func readJSONFile(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cli: read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("cli: decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("cli: encode %s: %w", filepath.Base(path), err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("cli: write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// savePublished saves the published model in dir with blocked.json, and copies only the screenshots and
// network records its evidence still names, so nothing of a hidden screen reaches the replica.
func savePublished(ctx context.Context, modelDir, dir string, m *model.Model, blocked []model.BlockedRoute) error {
	store, err := model.NewStore()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("cli: create %s: %w", dir, err)
	}
	if err := store.Save(ctx, dir, m); err != nil {
		return err
	}
	if err := model.WriteBlocked(ctx, dir, blocked); err != nil {
		return err
	}
	idx, err := model.ReadEvidenceIndex(ctx, modelDir)
	if err != nil {
		return err
	}
	kept := model.EvidenceIndex{Screenshots: map[string]string{}}
	src, dst := filepath.Join(modelDir, model.EvidenceDirName), filepath.Join(dir, model.EvidenceDirName)
	for _, ev := range m.Evidence {
		var rel string
		switch ev.Kind {
		case model.EvidenceScreenshot:
			rel = filepath.Join("screenshots", ev.Ref+".png")
			if h, ok := idx.Screenshots[ev.Ref]; ok {
				kept.Screenshots[ev.Ref] = h
			}
		case model.EvidenceNetwork:
			rel = filepath.Join("network", ev.Ref+".json")
		default:
			continue
		}
		if err := copyFile(filepath.Join(src, rel), filepath.Join(dst, rel)); err != nil {
			return err
		}
	}
	return model.WriteEvidenceIndex(ctx, dir, kept)
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cli: read evidence: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return fmt.Errorf("cli: create evidence folder: %w", err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return fmt.Errorf("cli: write evidence: %w", err)
	}
	return nil
}

// reviewReportArtifact is review/report.json, what the review hid and why.
func reviewReportArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: reviewStageName, Name: reviewReportName, FormatVersion: 1}
}

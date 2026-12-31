package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/review"
)

// ReviewSource gives the review command the model of the last run and the pending items of its stages.
type ReviewSource interface {
	// Review returns ErrNoData when no run has a model.
	Review(ctx context.Context) (ReviewInput, error)
}

// ReviewInput is the generated model (before the decisions) and the pending items of other stages.
type ReviewInput struct {
	Model *model.Model
	Extra []review.Item
}

// WorkspaceReview is the ReviewSource of the CLI: the model stage of the most recent run in the user cache.
type WorkspaceReview struct {
	// CacheDir returns the user cache folder; os.UserCacheDir in production.
	CacheDir func() (string, error)
}

// errNoReplica is returned when the last run made its brain and not the replica, which is what review and package use.
var errNoReplica = fmt.Errorf("%w: the last run made no replica", ErrNoData)

// Review loads the model and the pending items of the workspace of the last run.
func (s WorkspaceReview) Review(ctx context.Context) (ReviewInput, error) {
	cacheDir := s.CacheDir
	if cacheDir == nil {
		cacheDir = os.UserCacheDir
	}
	run, err := WorkspaceStatus(s).Status(ctx)
	if err != nil {
		return ReviewInput{}, err
	}
	base, err := cacheDir()
	if err != nil {
		return ReviewInput{}, fmt.Errorf("cli: user cache dir: %w", err)
	}
	ws, err := pipeline.DefaultWorkspace(func() (string, error) { return base, nil }, run.AnalysisKey)
	if err != nil {
		return ReviewInput{}, fmt.Errorf("cli: workspace of the last run: %w", err)
	}
	modelDir := filepath.Dir(ws.ArtifactPath(modelArtifact(model.ManifestFileName)))
	store, err := model.NewStore()
	if err != nil {
		return ReviewInput{}, err
	}
	m, err := store.Load(ctx, modelDir)
	if errors.Is(err, fs.ErrNotExist) {
		return ReviewInput{}, errNoReplica
	}
	if err != nil {
		return ReviewInput{}, err
	}
	extra, err := extraPending(ws.ArtifactPath(explore.ReportArtifact()), ws.ArtifactPath(execution.PendingArtifact()))
	if err != nil {
		return ReviewInput{}, err
	}
	extra = append(extra, changeItems(readChanges(ws.Root()))...)
	return ReviewInput{Model: m, Extra: extra}, nil
}

// reviewFlags are the decisions given on the command line (HU-REV-05).
type reviewFlags struct {
	hide, show, status, message, text, accept []string
	write, asJSON                             bool
}

// reviewCommand lists the pending items of the last run and, with --write, records the decisions of the
// dev in .bunji/review.yml of the repository (HU-REV-03, HU-REV-05).
func (a *App) reviewCommand(lang string) *cobra.Command {
	var f reviewFlags
	cmd := &cobra.Command{
		Use:   "review [path]",
		Short: a.tr.T(lang, keyCmdPrefix+"review"+keyShortSuffix),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			return a.runReview(cmd.Context(), cmd.OutOrStdout(), lang, root, f)
		},
	}
	fl := cmd.Flags()
	fl.StringArrayVar(&f.hide, "hide", nil, a.tr.T(lang, keyFlagReviewHide))
	fl.StringArrayVar(&f.show, "show", nil, a.tr.T(lang, keyFlagReviewShow))
	fl.StringArrayVar(&f.status, "status", nil, a.tr.T(lang, keyFlagReviewStatus))
	fl.StringArrayVar(&f.message, "message", nil, a.tr.T(lang, keyFlagReviewMessage))
	fl.StringArrayVar(&f.text, "text", nil, a.tr.T(lang, keyFlagReviewText))
	fl.StringArrayVar(&f.accept, "accept", nil, a.tr.T(lang, keyFlagReviewAccept))
	fl.BoolVar(&f.write, "write", false, a.tr.T(lang, keyFlagReviewWrite))
	fl.BoolVar(&f.asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

// reviewResult is the JSON output of the review command.
type reviewResult struct {
	File      string        `json:"file"`
	Written   bool          `json:"written"`
	Pending   []review.Item `json:"pending"`
	Undecided int           `json:"undecided"`
}

func (a *App) runReview(ctx context.Context, w io.Writer, lang, root string, f reviewFlags) error {
	in, err := a.loadReview(ctx)
	if err != nil {
		return err
	}
	path := review.Path(root)
	d, err := review.Load(path)
	if err != nil {
		return reviewFileError(err)
	}
	if err := applyReviewFlags(&d, in.Model, f); err != nil {
		return usageError(keyErrorUsage, err, err.Error())
	}
	items, err := review.Applier{Lang: lang}.Pending(*in.Model, d, in.Extra)
	if err != nil {
		return fmt.Errorf("cli: review: %w", err)
	}
	if f.write {
		if err := review.Save(path, d); err != nil {
			return reviewFileError(err)
		}
	}
	res := reviewResult{File: path, Written: f.write, Pending: items, Undecided: len(review.Undecided(items))}
	if res.Pending == nil {
		res.Pending = []review.Item{}
	}
	if f.asJSON {
		return writeJSON(w, res)
	}
	return a.printReview(w, lang, res, f.hasEdits())
}

func (a *App) loadReview(ctx context.Context) (ReviewInput, error) {
	if a.deps.Review == nil {
		return ReviewInput{}, &UserError{Key: keyNoRun, Err: ErrNoData}
	}
	in, err := a.deps.Review.Review(ctx)
	if errors.Is(err, errNoReplica) {
		return ReviewInput{}, &UserError{Key: keyNoReplica, Err: err}
	}
	if errors.Is(err, ErrNoData) {
		return ReviewInput{}, &UserError{Key: keyNoRun, Err: err}
	}
	if err != nil {
		return ReviewInput{}, fmt.Errorf("cli: read the model of the last run: %w", err)
	}
	return in, nil
}

// reviewFileError reports an invalid review.yml with its line and field, like config.yml.
func reviewFileError(err error) error {
	if errors.Is(err, review.ErrInvalid) {
		return &UserError{Key: keyReviewInvalid, Args: []any{err.Error()}, Err: err}
	}
	return fmt.Errorf("cli: review file: %w", err)
}

func (f reviewFlags) hasEdits() bool {
	return len(f.hide)+len(f.show)+len(f.status)+len(f.message)+len(f.text)+len(f.accept) > 0
}

// applyReviewFlags records the decisions in the order hide, show, status, message, text, accept.
func applyReviewFlags(d *review.Decisions, m *model.Model, f reviewFlags) error {
	for _, id := range f.hide {
		if err := d.SetVisibility(id, model.VisibilityHidden); err != nil {
			return err
		}
	}
	for _, id := range f.show {
		if err := d.SetVisibility(id, model.VisibilityVisible); err != nil {
			return err
		}
	}
	for _, kv := range f.status {
		id, v, err := splitAssign(kv)
		if err != nil {
			return err
		}
		if err := d.SetVisibility(id, model.Visibility(v)); err != nil {
			return err
		}
	}
	for _, kv := range f.message {
		id, msg, err := splitAssign(kv)
		if err != nil {
			return err
		}
		if err := d.SetMessage(id, msg); err != nil {
			return err
		}
	}
	if err := applyTextFlags(d, m, f.text); err != nil {
		return err
	}
	for _, id := range f.accept {
		d.Accept(id)
	}
	return nil
}

// applyTextFlags records each --text <id>.<lang>.<field>=<text> with the fingerprint of the entity.
func applyTextFlags(d *review.Decisions, m *model.Model, texts []string) error {
	for _, kv := range texts {
		key, text, err := splitAssign(kv)
		if err != nil {
			return err
		}
		parts := strings.Split(key, ".")
		if len(parts) != 3 {
			return fmt.Errorf("%w: %q is not <id>.<lang>.<field>", review.ErrUnknownTarget, key)
		}
		if err := d.SetText(parts[0], parts[1], parts[2], text, review.Fingerprint(m, parts[0])); err != nil {
			return err
		}
	}
	return nil
}

func splitAssign(kv string) (string, string, error) {
	k, v, ok := strings.Cut(kv, "=")
	if !ok || k == "" {
		return "", "", fmt.Errorf("%w: %q is not <id>=<value>", review.ErrUnknownTarget, kv)
	}
	return k, v, nil
}

// printReview lists the pending items, marked decided or not, and says whether the file was written.
func (a *App) printReview(w io.Writer, lang string, res reviewResult, edits bool) error {
	var out lines
	out.add("%s", a.tr.T(lang, keyReviewHeader, len(res.Pending), res.Undecided))
	for _, it := range res.Pending {
		mark := " "
		if it.Decided {
			mark = "x"
		}
		line := fmt.Sprintf("  [%s] %s  %s", mark, it.Kind, it.Subject)
		if it.Detail != "" {
			line += "  " + it.Detail
		}
		out.add("%s", line)
	}
	switch {
	case res.Written:
		out.add("%s", a.tr.T(lang, keyReviewWritten, res.File))
	case edits:
		out.add("%s", a.tr.T(lang, keyReviewNotWritten))
	}
	return out.flush(w)
}

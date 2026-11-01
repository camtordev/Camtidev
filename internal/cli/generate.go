package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/camtordev/camtidev/internal/config"
	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

// generateCommand builds `generate --path <repo> [--ref <commit|branch|tag>]` (HU-CLI-03, HU-CLI-04).
// Without a Generator in Deps it is a stub that answers ErrNotImplemented.
func (a *App) generateCommand(lang string) *cobra.Command {
	if a.deps.Generator == nil {
		return a.stubCommand(lang, "generate")
	}
	var path, ref string
	cmd := &cobra.Command{
		Use:   "generate",
		Short: a.tr.T(lang, keyCmdPrefix+"generate"+keyShortSuffix),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runGenerate(cmd.Context(), cmd.OutOrStdout(), lang, path, ref)
		},
	}
	cmd.Flags().StringVar(&path, pathFlag, ".", a.tr.T(lang, keyFlagPath))
	cmd.Flags().StringVar(&ref, refFlag, "", a.tr.T(lang, keyFlagRef))
	return cmd
}

// runGenerate loads config.yml before anything else, so an invalid file starts no stage
// (CA-CLI-04.2); its warnings are printed and the run continues (CA-CLI-04.3, CA-CLI-04.4).
func (a *App) runGenerate(ctx context.Context, out io.Writer, lang, path, ref string) error {
	cfgPath := config.Path(path)
	loaded, err := config.Load(cfgPath)
	if err != nil {
		return a.configError(lang, cfgPath, err)
	}
	a.printWarnings(lang, cfgPath, loaded.Warnings)
	progress := NewProgress(a.deps.Err, a.deps.Interactive, a.tr, lang)
	res, err := a.deps.Generator.Generate(ctx, GenerateRequest{
		Path: path, Ref: ref, Config: loaded.Config, Events: pipeline.EventFunc(progress.Handle),
	})
	if err != nil {
		return generateError(path, ref, err)
	}
	var text lines
	key := keyGenerateDone
	if !res.Identity.Reproducible {
		key = keyGenerateDirty
	}
	text.add("%s", a.tr.T(lang, key, res.Identity.Key, res.Identity.SHA))
	text.add("%s", a.tr.T(lang, keyGenerateWS, res.Workspace))
	return text.flush(out)
}

// configError translates an invalid config.yml, listing every issue with its line and field.
func (a *App) configError(lang, path string, err error) error {
	var ve *config.ValidationError
	if !errors.As(err, &ve) {
		return fmt.Errorf("cli: load %s: %w", path, err)
	}
	issues := make([]string, len(ve.Issues))
	for i, issue := range ve.Issues {
		if issue.Field == "" {
			issues[i] = a.tr.T(lang, keyConfigIssueRoot, issue.Line, issue.Message)
		} else {
			issues[i] = a.tr.T(lang, keyConfigIssue, issue.Line, issue.Field, issue.Message)
		}
	}
	return usageError(keyConfigInvalid, err, path, strings.Join(issues, "; "))
}

// printWarnings writes the configuration warnings to Err, translated.
func (a *App) printWarnings(lang, path string, warnings []config.Warning) {
	for _, w := range warnings {
		var msg string
		if w.Kind == config.WarningSecret {
			msg = a.tr.T(lang, keyWarnSecret, path, w.Line, w.Field)
		} else {
			msg = a.tr.T(lang, keyWarnUnknownField, path, w.Line, w.Field)
		}
		_, _ = fmt.Fprintln(a.deps.Err, msg)
	}
}

// generateError gives a translated message to the errors the dev can act on.
func generateError(path, ref string, err error) error {
	invalidRef := errors.Is(err, ingest.ErrInvalidSource) && ref != ""
	switch {
	case errors.Is(err, ingest.ErrUnknownRef), invalidRef:
		if ref == "" {
			ref = "HEAD"
		}
		return usageError(keyUnknownRef, err, ref)
	case errors.Is(err, ingest.ErrNotGitRepo), errors.Is(err, ingest.ErrInvalidSource):
		return usageError(keyNotGitRepo, err, path)
	case errors.Is(err, ingest.ErrChanged):
		return &UserError{Key: keySourceChanged, Err: err}
	default:
		return err
	}
}

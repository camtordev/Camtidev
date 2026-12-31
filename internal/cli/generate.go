package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/assist"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
)

// generateCommand builds `generate --path <repo> [--ref <commit|branch|tag>]` (HU-CLI-03, HU-CLI-04).
// Without a Generator in Deps it is a stub that answers ErrNotImplemented.
func (a *App) generateCommand(lang string) *cobra.Command {
	if a.deps.Generator == nil {
		return a.stubCommand(lang, "generate")
	}
	var opts generateOptions
	cmd := &cobra.Command{
		Use:   "generate",
		Short: a.tr.T(lang, keyCmdPrefix+"generate"+keyShortSuffix),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.pathSet = cmd.Flags().Changed(pathFlag)
			return a.runGenerate(cmd.Context(), cmd.OutOrStdout(), lang, opts)
		},
	}
	cmd.Flags().StringVar(&opts.path, pathFlag, ".", a.tr.T(lang, keyFlagPath))
	cmd.Flags().StringVar(&opts.url, urlFlag, "", a.tr.T(lang, keyFlagURL))
	cmd.Flags().StringVar(&opts.ref, refFlag, "", a.tr.T(lang, keyFlagRef))
	cmd.Flags().BoolVar(&opts.json, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	cmd.Flags().BoolVar(&opts.keepRunning, keepFlag, false, a.tr.T(lang, keyFlagKeepRunning))
	cmd.Flags().BoolVar(&opts.force, forceFlag, false, a.tr.T(lang, keyFlagForce))
	cmd.Flags().BoolVar(&opts.html, htmlFlag, false, a.tr.T(lang, keyFlagHTML))
	cmd.Flags().BoolVar(&opts.replica, "replica", false, a.tr.T(lang, keyFlagReplica))
	cmd.Flags().StringVar(&opts.level, "llm", assist.Code, a.tr.T(lang, keyFlagLLM))
	a.appFlags(cmd, lang, &opts.app)
	return cmd
}

// generateOptions are the flags of generate.
type generateOptions struct {
	path, ref   string
	url         string
	pathSet     bool
	json        bool
	keepRunning bool
	force       bool
	html        bool
	replica     bool
	level       string
	app         appOptions
}

// runGenerate loads config.yml before anything else, so an invalid file starts no stage
// (CA-CLI-04.2); its warnings are printed and the run continues (CA-CLI-04.3, CA-CLI-04.4). Questions
// of the assisted flow are asked in the terminal; with --json or without a terminal the run ends with
// exit code 2 and the question in the JSON output (CA-EJE-04.3).
func (a *App) runGenerate(ctx context.Context, out io.Writer, lang string, opts generateOptions) error {
	if err := validateRemoteFlags(opts); err != nil {
		return err
	}
	loaded, err := a.loadConfig(lang, opts)
	if err != nil {
		return err
	}
	app, readOnly, err := a.reach(ctx, lang, &opts, loaded.Config)
	if err != nil {
		return err
	}
	progress := NewProgress(a.deps.Err, a.deps.Interactive && !opts.json, a.tr, lang)
	if opts.url != "" {
		opts.path = "" // the default "." is not a local source
	}
	req := GenerateRequest{Path: opts.path, URL: opts.url, Ref: opts.ref, Config: loaded.Config,
		Events: pipeline.EventFunc(progress.Handle), KeepRunning: opts.keepRunning, Force: opts.force,
		HTML: opts.html, ReadOnly: readOnly, App: app, LLMLevel: opts.level,
		Replica: opts.replica && app == nil && !readOnly, Chrome: opts.app.chrome}
	if a.deps.Prompt && !opts.json {
		req.Asker = a.newTerminalAsker(lang)
	}
	res, err := a.deps.Generator.Generate(ctx, req)
	if opts.json {
		if jerr := writeJSON(out, generateReport(res, readOnly, err)); jerr != nil {
			return errors.Join(err, jerr)
		}
	}
	if err != nil {
		if !opts.json {
			a.printCodeBrain(lang, res)
		}
		return generateError(opts.target(), opts.ref, res.Workspace, err)
	}
	if opts.json {
		return nil
	}
	return a.printGenerated(out, lang, opts, res)
}

// reach says how far the run can go: to the system that the dev has running, to one that Bunji starts or, without a
// key, only to the code (CA-CLI-01.6, D-26). A visit to a running system goes on without a key, and without the
// model. A key that the provider rejects ends the run before any stage (HU-CLI-01).
func (a *App) reach(ctx context.Context, lang string, opts *generateOptions, cfg config.Config) (
	app *RunningApp, readOnly bool, err error) {
	if opts.level != assist.None && opts.level != assist.Map && opts.level != assist.Code {
		return nil, false, usageError(keyLLMLevel, ErrUsage, opts.level)
	}
	if app, err = opts.app.running(cfg); err != nil {
		return nil, false, err
	}
	if app != nil && opts.level == assist.None || a.deps.CheckLLM == nil {
		return app, false, nil
	}
	if err = a.deps.CheckLLM(ctx, cfg); !errors.Is(err, llm.ErrMissingAPIKey) {
		return app, false, err
	}
	warning := keyLLMMissingKey
	if app != nil {
		warning, opts.level = keyLLMAbsent, assist.None
	}
	_, _ = fmt.Fprintln(a.deps.Err, a.tr.T(lang, warning, cfg.LLM.APIKeyEnv))
	return app, app == nil, nil
}

// printCodeBrain says, in a run that failed, where the brain of the code is: the failure did not take it away.
func (a *App) printCodeBrain(lang string, res GenerateResult) {
	for _, line := range a.codeBrainLines(lang, res) {
		_, _ = fmt.Fprintln(a.deps.Err, line)
	}
}

// codeBrainLines name the brain that the code alone gives and its page, when the run wrote them.
func (a *App) codeBrainLines(lang string, res GenerateResult) []string {
	var out []string
	if res.CodeBrain != "" {
		out = append(out, a.tr.T(lang, keyGenerateCodeBrain, res.CodeBrain))
	}
	if res.CodeBrainHTML != "" {
		out = append(out, a.tr.T(lang, keyGenerateHTML, res.CodeBrainHTML))
	}
	return out
}

// printGenerated writes the summary of a finished run.
func (a *App) printGenerated(out io.Writer, lang string, opts generateOptions, res GenerateResult) error {
	var text lines
	key := keyGenerateDone
	if !res.Identity.Reproducible {
		key = keyGenerateDirty
	}
	text.add("%s", a.tr.T(lang, key, res.Identity.Key, res.Identity.SHA))
	text.add("%s", a.tr.T(lang, keyGenerateWS, res.Workspace))
	if res.Brain == "" {
		for _, line := range a.codeBrainLines(lang, res) {
			text.add("%s", line)
		}
	}
	if res.Brain != "" {
		text.add("%s", a.tr.T(lang, keyGenerateBrain, res.Brain))
	}
	if res.BrainHTML != "" {
		text.add("%s", a.tr.T(lang, keyGenerateHTML, res.BrainHTML))
	}
	a.printChanges(&text, lang, res.Changes)
	if opts.keepRunning {
		if sys, err := execution.LoadSystem(filepath.Join(res.Workspace, execution.StageName, execution.SystemFile),
			nil); err == nil {
			text.add("%s", a.tr.T(lang, keyGenerateRunning, sys.URL, sys.Project))
		}
	}
	return text.flush(out)
}

// loadConfig reads the config.yml of a local repository and prints its warnings; a remote repository uses
// the defaults (HU-CLI-02).
func (a *App) loadConfig(lang string, opts generateOptions) (config.Loaded, error) {
	if opts.url != "" {
		return config.Loaded{Config: config.Default()}, nil
	}
	cfgPath := config.Path(opts.path)
	loaded, err := config.Load(cfgPath)
	if err != nil {
		return config.Loaded{}, a.configError(lang, cfgPath, err)
	}
	a.printWarnings(lang, cfgPath, loaded.Warnings)
	return loaded, nil
}

// target names the source in messages: the path, or the URL without credentials.
func (o generateOptions) target() string {
	if o.url != "" {
		return ingest.NormalizeRepoURL(o.url)
	}
	return o.path
}

// validateRemoteFlags checks that --url comes with --ref and without --path.
func validateRemoteFlags(opts generateOptions) error {
	switch {
	case opts.url == "":
		return nil
	case opts.pathSet:
		return usageError(keyURLPathExclusive, ErrUsage)
	case opts.ref == "":
		return usageError(keyURLNeedsRef, ErrUsage)
	}
	return nil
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
func generateError(path, ref, workspace string, err error) error {
	if target := targetError(workspace, err); target != nil {
		return target
	}
	invalidRef := errors.Is(err, ingest.ErrInvalidSource) && ref != ""
	switch {
	case errors.Is(err, ingest.ErrNetwork):
		return &UserError{Key: keyRemoteNetwork, Args: []any{path}, Err: err}
	case errors.Is(err, ingest.ErrAuth):
		return &UserError{Key: keyRemoteAuth, Args: []any{path}, Err: err}
	case errors.Is(err, ingest.ErrRefNotFound):
		return usageError(keyUnknownRef, err, ref)
	case errors.Is(err, ingest.ErrUnknownRef), invalidRef:
		if ref == "" {
			ref = "HEAD"
		}
		return usageError(keyUnknownRef, err, ref)
	case errors.Is(err, ingest.ErrNotGitRepo), errors.Is(err, ingest.ErrInvalidSource):
		return usageError(keyNotGitRepo, err, path)
	case errors.Is(err, ingest.ErrTooLarge):
		return tooLargeError(err)
	case errors.Is(err, ingest.ErrChanged):
		return &UserError{Key: keySourceChanged, Err: err}
	case errors.Is(err, live.ErrNoBrowser):
		return usageError(keyNoBrowser, err)
	case errors.Is(err, ErrAppUnreachable):
		return &UserError{Key: keyAppUnreachable, Args: []any{err.Error()}, Err: err}
	case errors.Is(err, explore.ErrBrowser):
		return &UserError{Key: keyBrowserFailed, Args: []any{err.Error()}, Err: err}
	default:
		return err
	}
}

// tooLargeError reports both sizes in MB (CA-ING-04.2).
func tooLargeError(err error) error {
	var size *ingest.SizeError
	if !errors.As(err, &size) {
		return err
	}
	return &UserError{Key: keyRepoTooLarge, Args: []any{size.Size >> 20, size.Limit >> 20}, Err: err}
}

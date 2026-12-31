package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/assist"
	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/chat"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/guide"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
)

// assistantOptions are the flags that ask and serve share.
type assistantOptions struct {
	brain, path, level string
}

func (a *App) assistantFlags(cmd *cobra.Command, lang string, o *assistantOptions) {
	cmd.Flags().StringVar(&o.brain, "brain", "", a.tr.T(lang, keyFlagBrain))
	cmd.Flags().StringVar(&o.path, pathFlag, ".", a.tr.T(lang, keyFlagPath))
	cmd.Flags().StringVar(&o.level, "llm", assist.Map, a.tr.T(lang, keyFlagChatLLM))
}

// askCommand builds `ask "question"`: one answer from a brain.
func (a *App) askCommand(lang string) *cobra.Command {
	var opts assistantOptions
	var q chat.Question
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ask",
		Short: a.tr.T(lang, keyCmdPrefix+"ask"+keyShortSuffix),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError(keyAskOne, ErrUsage)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			who, _, err := a.assistant(cmd.Context(), lang, opts)
			if err != nil {
				return err
			}
			q.Text = args[0]
			res := who.Ask(cmd.Context(), q)
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), res)
			}
			return printAnswer(cmd.OutOrStdout(), res)
		},
	}
	a.assistantFlags(cmd, lang, &opts)
	cmd.Flags().StringVar(&q.Role, "role", "", a.tr.T(lang, keyFlagRole))
	cmd.Flags().StringVar(&q.Screen, "screen", "", a.tr.T(lang, keyFlagScreen))
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

// serveCommand builds `serve`: the page of a brain with its assistant, and the same for other programs. The key of the
// LLM stays in this process and never goes to the page.
func (a *App) serveCommand(lang string) *cobra.Command {
	var opts assistantOptions
	var addr string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: a.tr.T(lang, keyCmdPrefix+"serve"+keyShortSuffix),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			who, b, err := a.assistant(cmd.Context(), lang, opts)
			if err != nil {
				return err
			}
			return a.serve(cmd.Context(), cmd.OutOrStdout(), lang, addr, who, b)
		},
	}
	a.assistantFlags(cmd, lang, &opts)
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:8090", a.tr.T(lang, keyFlagAddr))
	return cmd
}

func (a *App) serve(ctx context.Context, out io.Writer, lang, addr string, who *chat.Assistant, b *bto.Brain) error {
	page, err := guide.Served(b)
	if err != nil {
		return fmt.Errorf("cli: serve: %w", err)
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return usageError(keyBadAddr, ErrUsage, addr)
	}
	// Only a server that the dev opens to others answers to any name.
	hosts := []string{"localhost", "127.0.0.1", "::1"}
	if ip := net.ParseIP(host); host == "" || ip != nil && !ip.IsLoopback() {
		hosts = []string{"*"}
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return usageError(keyBadAddr, err, addr)
	}
	if _, err := fmt.Fprintln(out, a.tr.T(lang, keyServing, "http://"+ln.Addr().String())); err != nil {
		return fmt.Errorf("cli: write: %w", err)
	}
	srv := &http.Server{Handler: who.Handler(page, hosts...), ReadHeaderTimeout: 10 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("cli: serve: %w", err)
	}
	return nil
}

// assistant opens the brain, the one of the last run when none is given, with the LLM of config.yml when it can be
// used. Without it the answers are simpler.
func (a *App) assistant(ctx context.Context, lang string, o assistantOptions) (*chat.Assistant, *bto.Brain, error) {
	b, err := a.openBrain(ctx, o.brain)
	if err != nil {
		return nil, nil, err
	}
	opt := chat.Options{Tr: a.tr, Logger: a.deps.Logger}
	loaded, err := config.Load(config.Path(o.path))
	if err != nil {
		return nil, nil, a.configError(lang, config.Path(o.path), err)
	}
	if o.level != assist.None && loaded.Config.LLM.Provider != "" && a.deps.Chat != nil {
		opt.LLM, err = a.deps.Chat(loaded.Config)
		if errors.Is(err, llm.ErrMissingAPIKey) {
			_, _ = fmt.Fprintln(a.deps.Err, a.tr.T(lang, keyChatNoModel, loaded.Config.LLM.APIKeyEnv))
			opt.LLM, err = nil, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("cli: the model of the assistant: %w", err)
		}
	}
	return chat.New(b, opt), b, nil
}

func (a *App) openBrain(ctx context.Context, path string) (*bto.Brain, error) {
	if path == "" {
		var err error
		if path, err = a.lastBrain(ctx); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, usageError(keyNoBrain, err, path)
	}
	b, err := bto.Decode(data)
	if err != nil {
		return nil, usageError(keyNoBrain, err, path)
	}
	return b, nil
}

// lastBrain is the brain of the last run: the whole one or, without it, the one of the code.
func (a *App) lastBrain(ctx context.Context) (string, error) {
	if a.deps.Status == nil {
		return "", &UserError{Key: keyNoRun, Err: ErrNoData}
	}
	run, err := a.deps.Status.Status(ctx)
	if err != nil {
		return "", &UserError{Key: keyNoRun, Err: err}
	}
	ws, err := pipeline.DefaultWorkspace(a.cacheDir(), run.AnalysisKey)
	if err != nil {
		return "", fmt.Errorf("cli: workspace of the last run: %w", err)
	}
	for _, p := range []string{brainPath(ws.Root(), brainStageName, brainFile),
		brainPath(ws.Root(), readStageName, codeBrainFile)} {
		if p != "" {
			return p, nil
		}
	}
	return "", &UserError{Key: keyNoRun, Err: fs.ErrNotExist}
}

func (a *App) cacheDir() func() (string, error) {
	if a.deps.CacheDir != nil {
		return a.deps.CacheDir
	}
	return os.UserCacheDir
}

func printAnswer(w io.Writer, res chat.Answer) error {
	var out lines
	out.add("%s", res.Text)
	for i, s := range res.Steps {
		out.add("  %d. %s", i+1, s.Text)
	}
	return out.flush(w)
}

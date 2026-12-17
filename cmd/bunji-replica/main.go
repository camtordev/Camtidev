package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/replica"
	"github.com/camtordev/bunji/internal/telemetry"
)

// defaultLang is the language of the command help.
const defaultLang = "es"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], env{out: os.Stdout, err: os.Stderr, lookup: os.LookupEnv})
	stop()
	os.Exit(code)
}

// env is what the commands read and write besides their flags.
type env struct {
	out, err io.Writer
	lookup   func(string) (string, bool)
	// ready, when set, receives the address the server listens on.
	ready func(addr string)
	// provider, when set, replaces the LLM provider of the configuration (tests).
	provider llm.Provider
}

// run executes args and returns the exit code: 0 on success, 1 on failure.
func run(ctx context.Context, args []string, e env) int {
	catalog, err := i18n.New(replica.Locales(), i18n.WithFallback(defaultLang))
	if err != nil {
		_, _ = fmt.Fprintln(e.err, "bunji-replica: load translations:", err)
		return 1
	}
	logger := telemetry.NewLogger(e.err, telemetry.LoggerOptions{Level: slog.LevelInfo})
	root := &cobra.Command{Use: "bunji-replica", Short: catalog.T(defaultLang, "replica.cmd.root.short"),
		SilenceUsage: true, SilenceErrors: true}
	root.SetOut(e.out)
	root.SetErr(e.err)
	root.AddCommand(serveCommand(catalog, e, logger), tokenCommand(catalog, e), guardCommand(catalog, e, logger),
		costCommand(catalog, e))
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		_, _ = fmt.Fprintln(e.err, "bunji-replica:", err)
		return 1
	}
	return 0
}

func serveCommand(tr *i18n.Catalog, e env, logger *slog.Logger) *cobra.Command {
	var opts serveOptions
	cmd := &cobra.Command{
		Use:   "serve",
		Short: tr.T(defaultLang, "replica.cmd.serve.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return serve(cmd.Context(), opts, tr, e, logger)
		},
	}
	cmd.Flags().StringVar(&opts.model, "model", "", "published model directory (review/published of generate)")
	cmd.Flags().StringVar(&opts.upstream, "upstream", "", "base URL of the running application")
	cmd.Flags().StringVar(&opts.listen, "listen", "127.0.0.1:8080", "address to listen on")
	cmd.Flags().StringVar(&opts.config, "config", "", "deployment configuration (replica.yml)")
	cmd.Flags().StringVar(&opts.pkg, "package", "",
		"package folder; its manifest is verified before start (bunji package)")
	cmd.Flags().StringVar(&opts.oauth, "oauth-upstream", "",
		"base URL of the login simulator of the package; oauth.json of --package lists its providers")
	cmd.Flags().StringVar(&opts.sessions, "sessions", "",
		"session recipe (session.json): one container and one database per link, through DOCKER_HOST")
	cmd.MarkFlagsMutuallyExclusive("model", "package")
	cmd.MarkFlagsMutuallyExclusive("upstream", "sessions")
	cmd.MarkFlagsOneRequired("upstream", "sessions")
	_ = cmd.MarkFlagRequired("config")
	return cmd
}

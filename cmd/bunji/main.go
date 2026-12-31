package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	i18nfiles "github.com/camtordev/bunji/i18n"
	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/explore/chrome"
	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/telemetry"
)

// defaultLang is the language of the messages when --lang is not given.
const defaultLang = "es"

// toolVersion is the bunji version; it is part of every analysis key (HU-ING-03).
const toolVersion = "0.1.0-dev"

// replicaImage is the local image of bunji-replica that bunji package uses; it is built when missing.
const replicaImage = "bunji-replica:" + toolVersion

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

// run wires the CLI and executes args; it is separate from main so it can be tested.
func run(args []string, stdout, stderr io.Writer) cli.ExitCode {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	catalog, err := i18n.New(i18nfiles.Files(), i18n.WithFallback(defaultLang))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "bunji: load translations:", err)
		return cli.ExitUsage
	}
	scratch := scratchRoot()
	ing, err := ingest.New(ingest.Options{ToolVersion: toolVersion, ScratchRoot: scratch})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "bunji: ingest:", err)
		return cli.ExitUsage
	}
	logger := telemetry.NewLogger(stderr, telemetry.LoggerOptions{Level: slog.LevelWarn})
	generator := cli.NewGenerator(cli.GeneratorDeps{Ingestor: ing, ScratchRoot: scratch, CacheDir: os.UserCacheDir,
		AdaptersDir: cli.UserAdaptersDir(), Logger: logger,
		Runner: execution.New(execution.Deps{Logger: logger}), Seeder: seed.New(seed.Deps{Logger: logger}),
		Launcher: chrome.ContainerLauncher{}, Wire: newWire(logger)})
	docker := pack.ExecDocker{}
	app := cli.New(cli.Deps{
		Out:         stdout,
		Err:         stderr,
		In:          os.Stdin,
		Prompt:      isTerminal(os.Stdin),
		Translator:  catalog,
		Lang:        defaultLang,
		Logger:      logger,
		Generator:   generator,
		AdaptersDir: cli.UserAdaptersDir(),
		CheckLLM:    cli.LLMCheck(llm.Deps{}),
		Chat: func(cfg config.Config) (llm.Gateway, error) {
			return llm.New(cfg.LLMConfig(), llm.Deps{Logger: logger})
		},
		Status: cli.WorkspaceStatus{CacheDir: os.UserCacheDir},
		Cost:   cli.WorkspaceCost{CacheDir: os.UserCacheDir},
		Review: cli.WorkspaceReview{CacheDir: os.UserCacheDir},
		Packager: cli.WorkspacePackager{CacheDir: os.UserCacheDir, ToolVersion: toolVersion, Docker: docker,
			EnsureReplica: func(ctx context.Context, ref string) error {
				return docker.EnsureReplica(ctx, ref, findReplicaBinary)
			}, EnsureImage: docker.EnsureImage},
		ReplicaImage: replicaImage,
		Interactive:  isTerminal(stderr),
	})
	return app.Run(ctx, args)
}

// isTerminal reports whether w is a character device, so progress is printed only to a TTY.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// scratchRoot is the folder of the ingest temporaries, next to the analysis workspaces in the user cache so
// that moving a finished copy is a rename. Empty when there is no cache folder: the ingest then uses the
// system temporary folder and nothing is swept.
func scratchRoot() string {
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "bunji-scratch")
}

// findReplicaBinary looks for bunji-replica next to bunji, then in PATH, to build its image.
func findReplicaBinary() (string, error) {
	if self, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(self), "bunji-replica")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	path, err := exec.LookPath("bunji-replica")
	if err != nil {
		return "", fmt.Errorf("bunji-replica: %w", err)
	}
	return path, nil
}

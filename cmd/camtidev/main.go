package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	i18nfiles "github.com/camtordev/camtidev/i18n"
	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/i18n"
)

// defaultLang is the language of the messages when --lang is not given.
const defaultLang = "es"

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

// run wires the CLI and executes args; it is separate from main so it can be tested.
func run(args []string, stdout, stderr io.Writer) cli.ExitCode {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	catalog, err := i18n.New(i18nfiles.Files(), i18n.WithFallback(defaultLang))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "camtidev: load translations:", err)
		return cli.ExitUsage
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	app := cli.New(cli.Deps{
		Out:        stdout,
		Err:        stderr,
		Translator: catalog,
		Lang:       defaultLang,
		Logger:     logger,
	})
	return app.Run(ctx, args)
}

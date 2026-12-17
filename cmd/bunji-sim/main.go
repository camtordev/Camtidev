package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/camtordev/bunji/internal/simulators"
	"github.com/camtordev/bunji/internal/simulators/catalog"
	catalogfiles "github.com/camtordev/bunji/simulators"
)

// Environment of the container, set by the sandbox that starts it.
const (
	envDir      = "BUNJI_SIM_DIR"
	envProxyIP  = "BUNJI_SIM_PROXY_IP"
	envUpstream = "BUNJI_SIM_UPSTREAM"

	defaultDir      = "/sim"
	defaultUpstream = "127.0.0.11:53"
)

func main() {
	os.Exit(run(os.Stderr))
}

func run(stderr io.Writer) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serve(ctx, logger, os.LookupEnv); err != nil {
		logger.Error("simulators stopped", "error", err)
		return 1
	}
	return 0
}

// serve starts the simulators and waits for ctx to end.
func serve(ctx context.Context, logger *slog.Logger, lookup func(string) (string, bool)) error {
	opts, err := optionsFrom(lookup)
	if err != nil {
		return err
	}
	m, err := simulators.New(opts)
	if err != nil {
		return fmt.Errorf("simulators: %w", err)
	}
	n, err := m.Start(ctx)
	if err != nil {
		return err
	}
	logger.Info("simulators ready", "dns", n.DNS, "proxy_ip", n.ProxyIP.String())
	<-ctx.Done()
	return m.Stop(context.WithoutCancel(ctx))
}

// optionsFrom builds the options of the Manager from the environment of the container.
func optionsFrom(lookup func(string) (string, bool)) (simulators.Options, error) {
	raw, ok := lookup(envProxyIP)
	ip := net.ParseIP(raw)
	if !ok || ip == nil {
		return simulators.Options{},
			fmt.Errorf("bunji-sim: %s must be the IP of this container, got %q", envProxyIP, raw)
	}
	cat, err := catalog.Load(catalogfiles.FS)
	if err != nil {
		return simulators.Options{}, fmt.Errorf("bunji-sim: load catalog: %w", err)
	}
	dir, upstream := get(lookup, envDir, defaultDir), get(lookup, envUpstream, defaultUpstream)
	if dir == "" {
		return simulators.Options{}, errors.New("bunji-sim: empty simulators directory")
	}
	return simulators.Options{Dir: dir, Catalog: cat, ProxyIP: ip, Upstream: upstream,
		Components: simulators.DefaultComponents()}, nil
}

func get(lookup func(string) (string, bool), key, def string) string {
	if v, ok := lookup(key); ok && v != "" {
		return v
	}
	return def
}

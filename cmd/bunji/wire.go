package main

import (
	"fmt"
	"hash/fnv"
	"log/slog"
	"path/filepath"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/seed/synth"
	"github.com/camtordev/bunji/internal/telemetry"
)

// newWire returns the function that builds, for each run, what depends on config.yml: the LLM gateway (only when
// a provider is configured), the runner with the repair agent and the closed sandbox with its limits, the
// synthetic data and the sweep of orphaned sandboxes.
func newWire(logger *slog.Logger) cli.WireFunc {
	return func(req cli.WireRequest) (cli.Wiring, error) {
		var gateway llm.Gateway
		if req.Config.LLM.Provider != "" {
			gw, err := newGateway(req, logger)
			if err != nil {
				return cli.Wiring{}, err
			}
			gateway = gw
		}
		memory, cpus, pids := req.Config.ContainerLimits()
		deps := execution.Deps{Logger: logger,
			Isolation: &sandbox.Isolation{Limits: sandbox.Limits{MemoryMB: memory, CPUs: cpus, PIDs: pids}}}
		if gateway != nil {
			deps.Repairer = cascade.NewLLMRepairer(gateway, logger)
		}
		engine := execution.New(deps)
		syn := &seed.Synthetic{Seed: seedOf(req.RepoID), Lang: req.Config.Language}
		if gateway != nil {
			syn.Mapper = synth.LLMMapper{Gateway: gateway}
		}
		return cli.Wiring{Runner: engine, LLM: gateway, Synthetic: syn, Sweep: engine.Sweep}, nil
	}
}

// newGateway builds the gateway of the configured provider; its usage goes to the workspace of the run, where
// bunji cost reads it. The API key is read from the environment variable named in config.yml.
func newGateway(req cli.WireRequest, logger *slog.Logger) (*llm.Client, error) {
	store := telemetry.NewFileStore(filepath.Join(req.Workspace, telemetry.UsageFileName))
	rec, err := telemetry.New(telemetry.Options{Store: store, Logger: logger})
	if err != nil {
		return nil, fmt.Errorf("usage recorder: %w", err)
	}
	gw, err := llm.New(req.Config.LLMConfig(), llm.Deps{Recorder: rec, Logger: logger})
	if err != nil {
		return nil, fmt.Errorf("llm gateway: %w", err)
	}
	return gw, nil
}

// seedOf derives the seed of the synthetic data from the repository, so the same project always gets the
// same data (CA-DAT-03.3).
func seedOf(repoID string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(repoID))
	return int64(h.Sum64() >> 1)
}

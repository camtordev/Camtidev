package main

import (
	"context"
	"fmt"
	"hash/fnv"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/seed/synth"
	"github.com/camtordev/bunji/internal/simulators"
	"github.com/camtordev/bunji/internal/telemetry"
)

// newWire returns the function that builds, for each run, what depends on config.yml: the LLM gateway (only when
// a provider is configured), the runner with the repair agent and the closed sandbox with its limits, the
// synthetic data and the sweep of orphaned sandboxes.
func newWire(logger *slog.Logger) cli.WireFunc {
	return func(ctx context.Context, req cli.WireRequest) (cli.Wiring, error) {
		var gateway llm.Gateway
		if req.Config.LLM.Provider != "" {
			gw, err := newGateway(req, logger)
			if err != nil {
				return cli.Wiring{}, err
			}
			gateway = gw
		}
		if req.OnlyLLM {
			return cli.Wiring{LLM: gateway}, nil
		}
		memory, cpus, pids := req.Config.ContainerLimits()
		iso := &sandbox.Isolation{Limits: sandbox.Limits{MemoryMB: memory, CPUs: cpus, PIDs: pids}}
		prepare := withSimulators(ctx, iso, req.Workspace, logger)
		engine := execution.New(depsWith(iso, gateway, req.Config.LLMConfig().FreeAgent(), logger))
		syn := &seed.Synthetic{Seed: seedOf(req.RepoID), Lang: req.Config.Language}
		if gateway != nil {
			syn.Mapper = synth.LLMMapper{Gateway: gateway}
		}
		return cli.Wiring{Runner: engine, LLM: gateway, Synthetic: syn, Prepare: prepare, Sweep: engine.Sweep}, nil
	}
}

// repairIterations is how many times the repair agent may correct a failed build before the assisted flow takes over
// (CA-EJE-03.2). Without a limit the agent would never run.
const repairIterations = 5

// executionDeps returns the dependencies of the execution engine: the closed sandbox, the Guide, which works also
// without an LLM, and, when there is one, the repair agent with its limit of iterations.
func executionDeps(iso *sandbox.Isolation, gateway llm.Gateway, logger *slog.Logger) execution.Deps {
	return depsWith(iso, gateway, true, logger)
}

// depsWith is executionDeps with the repair agent only when free: a small model of this machine only chooses between
// the candidates of the Guide (llm.agent).
func depsWith(iso *sandbox.Isolation, gateway llm.Gateway, free bool, logger *slog.Logger) execution.Deps {
	deps := execution.Deps{Logger: logger, Isolation: iso}
	var agent *cascade.LLMRepairer
	if gateway != nil && free {
		agent = cascade.NewLLMRepairer(gateway, logger)
		deps.Repairer = agent
		deps.MaxRepairs = repairIterations
	}
	deps.Guide = cascade.NewGuide(gateway, logger, agent)
	return deps
}

// newGateway builds the gateway of the configured provider; its usage goes to the workspace of the run, where
// bunji cost reads it. The API key is read from the environment variable named in config.yml.
func newGateway(req cli.WireRequest, logger *slog.Logger) (llm.Gateway, error) {
	store := telemetry.NewFileStore(filepath.Join(req.Workspace, telemetry.UsageFileName))
	rec, err := telemetry.New(telemetry.Options{Store: store, Logger: logger})
	if err != nil {
		return nil, fmt.Errorf("usage recorder: %w", err)
	}
	gw, err := llm.New(req.Config.LLMConfig(), llm.Deps{Recorder: rec, Logger: logger})
	if err != nil {
		return nil, fmt.Errorf("llm gateway: %w", err)
	}
	guard := llm.NewGuard(gw, logger)
	if llm.IsLocal(req.Config.LLM.BaseURL) {
		guard = guard.Local(llm.SystemClock{})
	}
	return guard, nil
}

// seedOf derives the seed of the synthetic data from the repository, so the same project always gets the
// same data (CA-DAT-03.3).
func seedOf(repoID string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(repoID))
	return int64(h.Sum64() >> 1)
}

// simulatorsImage is the local image of bunji-sim; it is built from the binary when it is missing.
const simulatorsImage = "bunji-sim:" + toolVersion

// withSimulators sets the simulators container on iso and returns the stage that prepares their authority. Without
// the image or the bunji-sim binary to build it, the sandbox stays closed with no simulators and the run goes on:
// the system just cannot reach anything external.
func withSimulators(ctx context.Context, iso *sandbox.Isolation, workspace string,
	logger *slog.Logger) []pipeline.Stage {
	err := sandbox.EnsureSimulatorsImage(ctx, sandbox.ExecCommander{}, simulatorsImage, findSimBinary)
	if err != nil {
		logger.WarnContext(ctx, "simulators disabled: external services will be unreachable", "error", err)
		return nil
	}
	dir := filepath.Join(workspace, simulators.StageName)
	iso.Simulators = &sandbox.SimulatorsService{Image: simulatorsImage, Volumes: []string{dir + ":/sim"},
		Env: map[string]string{"BUNJI_SIM_DIR": "/sim"}}
	iso.TrustDir = filepath.Join(dir, simulators.TrustDirName)
	return []pipeline.Stage{simulators.NewStage(nil)}
}

// findSimBinary looks for bunji-sim next to bunji or in the PATH.
func findSimBinary() (string, error) {
	if self, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(self), "bunji-sim")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	path, err := exec.LookPath("bunji-sim")
	if err != nil {
		return "", fmt.Errorf("bunji-sim: %w", err)
	}
	return path, nil
}

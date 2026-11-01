// Package railpack builds a component image with the pinned Railpack CLI and Docker's BuildKit.
//
// Throwaway P1 code. The flow is `railpack prepare` (build plan) followed by `docker buildx build`
// with the Railpack BuildKit frontend, so no separate BuildKit daemon is needed.
package railpack

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Version is the pinned Railpack release; the CLI on PATH must report it.
const Version = "0.43.0"

// Frontend is the Railpack BuildKit frontend image for the pinned version.
const Frontend = "ghcr.io/railwayapp/railpack-frontend:v" + Version

// Builder runs Railpack.
type Builder struct {
	// Binary is the railpack executable; defaults to "railpack".
	Binary string
	// LogDir receives one log file per build.
	LogDir string
	// Env is the opt-in host workaround for TLS-inspecting proxies; empty means off.
	Env BuildEnv
}

// Result of a build attempt. Log holds the combined output, also when the build fails.
type Result struct {
	Image string
	Log   string
}

// CheckVersion fails when the CLI is missing or is not the pinned version.
func (b Builder) CheckVersion(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, b.bin(), "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("railpack not available: %w", err)
	}
	if !strings.Contains(string(out), Version) {
		return fmt.Errorf("railpack version mismatch: want %s, got %s", Version, strings.TrimSpace(string(out)))
	}
	return nil
}

// Build prepares the plan for dir and builds it as image. env holds Railpack options such as
// RAILPACK_START_CMD; they are passed as --env to the planner.
func (b Builder) Build(ctx context.Context, dir, image string, env map[string]string) (Result, error) {
	planDir := filepath.Join(b.LogDir, "plan-"+sanitize(image))
	if err := os.MkdirAll(planDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("plan dir: %w", err)
	}
	plan := filepath.Join(planDir, "railpack-plan.json")
	args := []string{"prepare", dir, "--plan-out", plan}
	for _, k := range sortedKeys(env) {
		args = append(args, "--env", k+"="+env[k])
	}
	var log bytes.Buffer
	if err := run(ctx, &log, b.bin(), args...); err != nil {
		return b.finish(image, &log, fmt.Errorf("railpack prepare: %w", err))
	}
	buildArgs := []string{"buildx", "build", "--load", "-t", image,
		"--build-arg", "BUILDKIT_SYNTAX=" + Frontend, "-f", plan}
	if b.Env.Enabled() {
		if err := b.Env.patchPlan(plan); err != nil {
			return b.finish(image, &log, err)
		}
	}
	// Railpack exposes --env values to build steps as BuildKit secrets with the same name.
	var secretEnv []string
	for _, k := range sortedKeys(env) {
		buildArgs = append(buildArgs, "--secret", "id="+k+",env="+k)
		secretEnv = append(secretEnv, k+"="+env[k])
	}
	buildArgs = append(buildArgs, dir)
	if err := runEnv(ctx, &log, secretEnv, "docker", buildArgs...); err != nil {
		return b.finish(image, &log, fmt.Errorf("docker buildx build: %w", err))
	}
	return b.finish(image, &log, nil)
}

func (b Builder) finish(image string, log *bytes.Buffer, err error) (Result, error) {
	_ = os.WriteFile(filepath.Join(b.LogDir, "build-"+sanitize(image)+".log"), log.Bytes(), 0o644)
	return Result{Image: image, Log: log.String()}, err
}

func (b Builder) bin() string {
	if b.Binary == "" {
		return "railpack"
	}
	return b.Binary
}

func run(ctx context.Context, log *bytes.Buffer, name string, args ...string) error {
	return runEnv(ctx, log, nil, name, args...)
}

func runEnv(ctx context.Context, log *bytes.Buffer, env []string, name string, args ...string) error {
	fmt.Fprintf(log, "$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdout = log
	cmd.Stderr = log
	return cmd.Run()
}

func sanitize(s string) string {
	return strings.NewReplacer("/", "_", ":", "_").Replace(s)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

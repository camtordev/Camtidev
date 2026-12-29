package sandbox

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// RailpackVersion is the pinned Railpack release; the CLI must report it.
const RailpackVersion = "0.43.0"

// railpackFrontend is the BuildKit frontend image of the pinned Railpack version.
const railpackFrontend = "ghcr.io/railwayapp/railpack-frontend:v" + RailpackVersion

// Sentinel errors of the builder.
var (
	// ErrRailpackVersion reports a missing Railpack CLI or another version than RailpackVersion.
	ErrRailpackVersion = errors.New("sandbox: railpack version mismatch")
	// ErrPrepare reports a failed `railpack prepare` (no build plan).
	ErrPrepare = errors.New("sandbox: railpack prepare failed")
	// ErrBuild reports a failed image build.
	ErrBuild = errors.New("sandbox: image build failed")
)

// PlanPatcher changes a Railpack build plan before the build. Production passes nil; integration
// tests use it to adapt builds to a restricted network.
type PlanPatcher interface {
	// PatchPlan rewrites the plan file at path.
	PatchPlan(ctx context.Context, path string) error
}

// Builder builds component images with the Railpack CLI and the BuildKit of Docker.
type Builder struct {
	// Binary is the railpack executable; empty means "railpack".
	Binary string
	// Commander runs the commands.
	Commander Commander
	// Patcher, when not nil, rewrites each plan before its build.
	Patcher PlanPatcher
}

// BuildRequest is one component build.
type BuildRequest struct {
	// Dir is the component directory.
	Dir string
	// Image is the tag of the result.
	Image string
	// Env are Railpack variables, passed to the planner and as BuildKit secrets.
	Env map[string]string
	// StripOrigins are removed from the compiled files after the build (HU-EJE-08).
	StripOrigins []string
	// WorkDir receives the plan and the build log.
	WorkDir string
}

func (b Builder) bin() string {
	if b.Binary == "" {
		return "railpack"
	}
	return b.Binary
}

// CheckVersion fails with ErrRailpackVersion when the CLI is missing or not RailpackVersion.
func (b Builder) CheckVersion(ctx context.Context) error {
	out, err := b.Commander.Run(ctx, Cmd{Name: b.bin(), Args: []string{"--version"}})
	if err != nil || !strings.Contains(out, RailpackVersion) {
		return fmt.Errorf("%w: want %s, got %q: %v", ErrRailpackVersion, RailpackVersion, strings.TrimSpace(out), err)
	}
	return nil
}

// Build prepares the plan of req.Dir and builds req.Image. The returned log has the output of both
// steps, also on failure; it is saved as build.log in req.WorkDir.
func (b Builder) Build(ctx context.Context, req BuildRequest) (string, error) {
	if err := os.MkdirAll(req.WorkDir, 0o750); err != nil {
		return "", fmt.Errorf("sandbox: build dir: %w", err)
	}
	var log strings.Builder
	plan := filepath.Join(req.WorkDir, "railpack-plan.json")
	keys := slices.Sorted(maps.Keys(req.Env))
	args := []string{"prepare", req.Dir, "--plan-out", plan}
	for _, k := range keys {
		args = append(args, "--env", k+"="+req.Env[k])
	}
	provider, err := phpProvider(req)
	if err != nil {
		return "", err
	}
	args = append(args, provider...)
	err = b.step(ctx, &log, Cmd{Name: b.bin(), Args: args}, ErrPrepare)
	if err == nil {
		err = adaptPlan(plan, req)
	}
	if err == nil && b.Patcher != nil {
		err = b.Patcher.PatchPlan(ctx, plan)
	}
	if err == nil {
		buildArgs := []string{"buildx", "build", "--load", "-t", req.Image,
			"--build-arg", "BUILDKIT_SYNTAX=" + railpackFrontend, "-f", plan}
		var secretEnv []string
		// Railpack reads its --env values in build steps as BuildKit secrets with the same name.
		for _, k := range keys {
			buildArgs = append(buildArgs, "--secret", "id="+k+",env="+k)
			secretEnv = append(secretEnv, k+"="+req.Env[k])
		}
		buildArgs = append(buildArgs, req.Dir)
		err = b.step(ctx, &log, Cmd{Name: "docker", Args: buildArgs, Env: secretEnv}, ErrBuild)
	}
	if err == nil && len(req.StripOrigins) > 0 {
		err = b.stripOrigins(ctx, &log, req)
	}
	if werr := os.WriteFile(filepath.Join(req.WorkDir, "build.log"), []byte(log.String()), 0o600); werr != nil {
		err = errors.Join(err, fmt.Errorf("sandbox: save build log: %w", werr))
	}
	return log.String(), err
}

// adaptPlan changes in the plan of req what Railpack has no option for.
func adaptPlan(plan string, req BuildRequest) error {
	if err := adaptPHP(plan, req.Dir, req.Env); err != nil {
		return err
	}
	if err := adaptRuby(plan, req.Env); err != nil {
		return err
	}
	for _, adapt := range []func(string) error{adaptCorepack, adaptDownloads, allowNoCache} {
		if err := adapt(plan); err != nil {
			return err
		}
	}
	return nil
}

func (b Builder) step(ctx context.Context, log *strings.Builder, c Cmd, kind error) error {
	fmt.Fprintf(log, "$ %s\n", c)
	out, err := b.Commander.Run(ctx, c)
	log.WriteString(out)
	if err != nil {
		return fmt.Errorf("%w: %w", kind, err)
	}
	return nil
}

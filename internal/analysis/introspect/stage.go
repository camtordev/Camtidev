package introspect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/pipeline"
)

// Names of the stage and its artifacts.
const (
	// StageName is the stage that introspects the running system, after seed and before explore.
	StageName = "introspect"
	// BootStageName is the part of the introspection that starts the program of a component again, before seed.
	BootStageName = "introspect-boot"
	// FactsFileName holds the facts of the introspection, in the format of analysis/facts.json.
	FactsFileName = "facts.json"
	// ReportFileName says, per component, where its routes come from.
	ReportFileName = "report.json"
	// EvidenceDirName holds the outputs of the introspection.
	EvidenceDirName = "evidence"
)

// FactsArtifact is introspect/facts.json.
func FactsArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: FactsFileName, FormatVersion: analysis.FormatVersion}
}

// ReportArtifact is introspect/report.json.
func ReportArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: ReportFileName, FormatVersion: 1}
}

// EvidenceArtifact is introspect/evidence, the folder with the outputs of the introspection.
func EvidenceArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: EvidenceDirName, FormatVersion: 1}
}

// StageOptions configure the stage.
type StageOptions struct {
	// Adapters are the loaded adapters; their introspection says how each framework lists its routes.
	Adapters []adapter.Adapter
	// Exec overrides the running system of the execution stage; for tests.
	Exec Exec
	// AfterBoot adds what the boot stage of the same run found; the commands that start the application are its own.
	AfterBoot bool
}

// Stage introspects the running system (HU-ANA-02).
type Stage struct {
	opts StageOptions
	// boot makes it the stage that runs only the commands that start the application.
	boot bool
}

var _ pipeline.Stage = (*Stage)(nil)

// NewStage returns the introspection stage.
func NewStage(opts StageOptions) *Stage { return &Stage{opts: opts} }

// NewBootStage returns the stage that lists the routes of the frameworks whose command starts the application again. An
// application may create or empty its tables when it starts, so it runs before the test data exists.
func NewBootStage(opts StageOptions) *Stage { return &Stage{opts: opts, boot: true} }

// Name returns StageName, or BootStageName for the boot stage.
func (s *Stage) Name() string {
	if s.boot {
		return BootStageName
	}
	return StageName
}

// own returns the reference to an artifact of this stage.
func (s *Stage) own(ref pipeline.ArtifactRef) pipeline.ArtifactRef {
	ref.Stage = s.Name()
	return ref
}

// Inputs are the running system and the recipe of the execution stage.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	in := []pipeline.ArtifactRef{execution.SystemArtifact(), execution.RecipeArtifact()}
	if s.opts.AfterBoot {
		in = append(in, bootArtifacts()...)
	}
	return in
}

// Outputs are facts.json, report.json and the evidence folder.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{s.own(FactsArtifact()), s.own(ReportArtifact()), s.own(EvidenceArtifact())}
}

// reader runs the commands of the introspection, which only read, in the running system.
type reader struct{ sys *execution.System }

// Exec implements Exec.
func (r reader) Exec(ctx context.Context, component string, env map[string]string, command ...string) (string, error) {
	return r.sys.Read(ctx, component, env, command...)
}

// Run introspects each component of the recipe. A failed introspection is logged and reported; the stage still
// succeeds, since the static routes remain (CA-ANA-02.3).
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	exec := s.opts.Exec
	if exec == nil {
		sys, err := execution.LoadSystem(env.InputPath(execution.SystemArtifact()), nil)
		if err != nil {
			return err
		}
		exec = reader{sys}
	}
	rc, err := recipe.Load(env.InputPath(execution.RecipeArtifact()))
	if err != nil {
		return err
	}
	comps := make([]Component, 0, len(rc.Components))
	for _, c := range rc.Components {
		comps = append(comps, Component{Name: c.Name, Framework: c.Framework})
	}
	if rc.Compose != nil && rc.Compose.Framework != "" {
		comps = append(comps, Component{Name: rc.Compose.WebService, Framework: rc.Compose.Framework})
	}
	in := New(s.adapters(), exec, env.Logger)
	res, err := in.Run(ctx, comps)
	if err != nil {
		return err
	}
	if err := in.DeclaredFields(ctx, comps, &res); err != nil {
		return err
	}
	if s.opts.AfterBoot {
		if err := addBoot(env, &res); err != nil {
			return err
		}
		if err := addTables(env.Workspace.ArtifactPath(schemaArtifact), &res); err != nil {
			return err
		}
	}
	return errors.Join(writeOutputs(env.OutputPath(EvidenceDirName), res.Outputs),
		writeJSON(env.OutputPath(FactsFileName), map[string]any{"formatVersion": analysis.FormatVersion,
			"facts": res.Facts}),
		writeJSON(env.OutputPath(ReportFileName), map[string]any{"formatVersion": 1, "components": res.Report}))
}

func writeOutputs(dir string, outs []Output) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("introspect: %w", err)
	}
	for _, o := range outs {
		path := filepath.Join(dir, filepath.FromSlash(o.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return fmt.Errorf("introspect: %w", err)
		}
		if err := os.WriteFile(path, o.Data, 0o600); err != nil {
			return fmt.Errorf("introspect: write %s: %w", o.Name, err)
		}
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("introspect: encode %s: %w", path, err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("introspect: write %s: %w", path, err)
	}
	return nil
}

package pipelinetest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/camtordev/camtidev/internal/pipeline"
)

// Stage is a fake pipeline.Stage. Without RunFunc it writes every output deterministically: a header line
// followed by the content of each input, so a change upstream changes the output.
type Stage struct {
	// StageName is returned by Name.
	StageName string
	// In is returned by Inputs.
	In []pipeline.ArtifactRef
	// Out is returned by Outputs.
	Out []pipeline.ArtifactRef
	// RunFunc, when set, replaces the default behaviour.
	RunFunc func(ctx context.Context, env pipeline.StageEnv) error

	mu    sync.Mutex
	calls int
}

// Name returns StageName.
func (s *Stage) Name() string { return s.StageName }

// Inputs returns In.
func (s *Stage) Inputs() []pipeline.ArtifactRef { return s.In }

// Outputs returns Out.
func (s *Stage) Outputs() []pipeline.ArtifactRef { return s.Out }

// Calls returns how many times Run was called.
func (s *Stage) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// Run counts the call and runs RunFunc or WriteOutputs.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	if s.RunFunc != nil {
		return s.RunFunc(ctx, env)
	}
	return s.WriteOutputs(ctx, env)
}

// WriteOutputs writes the default content of every output of s.
func (s *Stage) WriteOutputs(ctx context.Context, env pipeline.StageEnv) error {
	for _, out := range s.Out {
		if err := s.writeOutput(ctx, env, out); err != nil {
			return err
		}
	}
	return nil
}

func (s *Stage) writeOutput(ctx context.Context, env pipeline.StageEnv, out pipeline.ArtifactRef) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("pipelinetest: %w", err)
	}
	content := []byte(fmt.Sprintf("%s produced by %s\n", out, s.StageName))
	for _, in := range s.In {
		data, err := os.ReadFile(env.InputPath(in))
		if err != nil {
			return fmt.Errorf("pipelinetest: read input %s: %w", in, err)
		}
		content = append(content, data...)
	}
	path := env.OutputPath(out.Name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("pipelinetest: %w", err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return fmt.Errorf("pipelinetest: write %s: %w", out, err)
	}
	return nil
}

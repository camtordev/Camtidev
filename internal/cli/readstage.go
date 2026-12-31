package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/brainmap"
	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/guide"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// The stage that reads the code and its files.
const (
	readStageName    = "read"
	codeBrainFile    = "code.bto"
	codeBrainPageExt = ".html"
)

// readStage reads the code of the isolated copy, without building or running it, and writes the brain that the code
// alone gives (ADR-034). It goes before everything that can fail: there is a brain even if the system does not start.
type readStage struct {
	// name and lang are the name of the project and the language of the brain.
	name, lang string
	// html also writes the page of the brain.
	html bool
	// exclude are the exclude_paths of config.yml: the brain does not name them.
	exclude []string
}

var (
	_ pipeline.Stage      = readStage{}
	_ pipeline.Standalone = readStage{}
)

func (readStage) Name() string { return readStageName }

// Standalone keeps a run whose only work is to read from starting the system.
func (readStage) Standalone() bool { return true }

func (readStage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact()}
}

func (s readStage) Outputs() []pipeline.ArtifactRef {
	out := []pipeline.ArtifactRef{{Stage: readStageName, Name: codeBrainFile, FormatVersion: 2}}
	if s.html {
		out = append(out, pipeline.ArtifactRef{Stage: readStageName, Name: codeBrainFile + codeBrainPageExt,
			FormatVersion: 2})
	}
	return out
}

// Run writes read/code.bto. A code that the reader does not understand gives a brain that says so, and never stops the
// run: the rest of the stages do not need it.
func (s readStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	b, err := s.read(env.InputPath(ingest.SourceArtifact()))
	if err != nil {
		env.Logger.WarnContext(ctx, "the code could not be read", "error", err)
		b = brainmap.Build(brainmap.Input{Name: s.name, Lang: s.lang, Code: &codemap.Map{
			Missing: []string{"the code could not be read"}}})
	}
	data, err := bto.Encode(b)
	if err != nil {
		return fmt.Errorf("cli: brain of the code: %w", err)
	}
	if err := os.WriteFile(env.OutputPath(codeBrainFile), data, 0o600); err != nil {
		return fmt.Errorf("cli: brain of the code: write: %w", err)
	}
	if s.html {
		page, err := guide.HTML(b)
		if err != nil {
			return fmt.Errorf("cli: page of the code: %w", err)
		}
		if err := os.WriteFile(env.OutputPath(codeBrainFile+codeBrainPageExt), page, 0o600); err != nil {
			return fmt.Errorf("cli: page of the code: write: %w", err)
		}
	}
	env.Logger.InfoContext(ctx, "brain of the code written", "bytes", len(data), "screens", b.Manifest.Coverage.Screens)
	return nil
}

func (s readStage) read(root string) (*bto.Brain, error) {
	m, err := codemap.Read(root)
	if err != nil {
		return nil, fmt.Errorf("cli: read the code: %w", err)
	}
	s.hide(m)
	b := brainmap.Build(brainmap.Input{Name: s.name, Lang: s.lang, Code: m})
	if wrong := bto.Validate(b); len(wrong) > 0 {
		return nil, fmt.Errorf("cli: the brain of the code is not valid: %s",
			strings.Join(wrong[:min(5, len(wrong))], "; "))
	}
	return b, nil
}

// hide takes out of the map the paths that the dev excluded, and what leads to them.
func (s readStage) hide(m *codemap.Map) {
	if len(s.exclude) == 0 {
		return
	}
	private := func(p string) bool { return explore.Excluded(s.exclude, p) }
	m.Routes = slices.DeleteFunc(m.Routes, func(r codemap.Route) bool { return private(r.Path) })
	for i := range m.Routes {
		r := &m.Routes[i]
		r.Links = slices.DeleteFunc(r.Links, func(l codemap.Link) bool { return private(l.To) })
		r.Forms = slices.DeleteFunc(r.Forms, func(f codemap.Form) bool { return private(f.Action) })
		r.Then = slices.DeleteFunc(r.Then, private)
	}
}

// codeBrainPath is the path of a file of the reading in the workspace, or empty when the run did not write it.
func codeBrainPath(workspace, name string) string {
	p := filepath.Join(workspace, readStageName, name)
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

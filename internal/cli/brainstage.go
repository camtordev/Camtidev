package cli

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/brainmap"
	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/guide"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// The stages that write a brain and their files.
const (
	readStageName  = "read"
	codeBrainFile  = "code.bto"
	brainStageName = "brain"
	brainFile      = "brain.bto"
	brainPageExt   = ".html"
)

// brainStage writes the brain of the system in the format bto/2 (ADR-033), and its page when asked. It only reads
// saved artifacts, so it never starts the system.
//
// It runs twice: before everything that can fail, with the code alone, so that there is a brain even if the system
// does not start (ADR-034), and after the visit to the running system, joining the two.
type brainStage struct {
	// stage and file are the name of the stage and of the brain that it writes.
	stage, file string
	// seen says that the visit to the running system goes in, and tried that what its forms answered does too.
	seen, tried bool
	// name and lang are the name of the project and the language of the brain.
	name, lang string
	// html also writes the page of the brain.
	html   bool
	hidden hider
	// help completes the brain; its zero value asks nothing.
	help helper
}

var (
	_ pipeline.Stage      = brainStage{}
	_ pipeline.Standalone = brainStage{}
	_ pipeline.Refresher  = brainStage{}
)

func (s brainStage) Name() string { return s.stage }

// Standalone keeps a run whose only work is the brain from starting the system.
func (brainStage) Standalone() bool { return true }

// Refresh makes the brain again in every run: the dev may have hidden a screen since the last one.
func (brainStage) Refresh() bool { return true }

func (s brainStage) Inputs() []pipeline.ArtifactRef {
	if s.tried {
		return []pipeline.ArtifactRef{ingest.SourceArtifact(), lookArtifact(), formsArtifact()}
	}
	if s.seen {
		return []pipeline.ArtifactRef{ingest.SourceArtifact(), lookArtifact()}
	}
	return []pipeline.ArtifactRef{ingest.SourceArtifact()}
}

func (s brainStage) Outputs() []pipeline.ArtifactRef {
	out := []pipeline.ArtifactRef{{Stage: s.stage, Name: s.file, FormatVersion: 2}}
	if s.html {
		out = append(out, pipeline.ArtifactRef{Stage: s.stage, Name: s.file + brainPageExt, FormatVersion: 2})
	}
	return out
}

// Run builds and writes the brain. A code that the reader does not understand gives a brain that says so, and does not
// stop the run.
func (s brainStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	in := brainmap.Input{Name: s.name, Lang: s.lang}
	m, err := codemap.Read(env.InputPath(ingest.SourceArtifact()))
	if err != nil {
		env.Logger.WarnContext(ctx, "the code could not be read", "error", err)
		m = &codemap.Map{Missing: []string{"the code could not be read"}}
	}
	if err := s.hidden.hide(m); err != nil {
		return fmt.Errorf("cli: brain: %w", err)
	}
	sent := s.help.fill(ctx, env, m)
	in.Code = m
	why := ""
	if s.seen {
		if in.App, why, err = s.visit(env); err != nil {
			return err
		}
	}
	if s.tried && in.App != nil {
		var forms map[string]observedForm
		if err := readJSONFile(env.InputPath(formsArtifact()), &forms); err != nil {
			return err
		}
		observe(in.App, forms, m.Has)
	}
	b := brainmap.Build(in)
	if s.seen && in.App == nil {
		b.Manifest.Missing = append(b.Manifest.Missing,
			strings.TrimSuffix("the system started but could not be visited: "+why, ": "))
	}
	s.help.explain(ctx, env, b, brainmap.Functions(m), sent)
	if wrong := bto.Validate(b); len(wrong) > 0 {
		return fmt.Errorf("cli: the brain is not valid: %s", strings.Join(wrong[:min(5, len(wrong))], "; "))
	}
	c := b.Manifest.Coverage
	env.Logger.InfoContext(ctx, "brain written", "screens", c.Screens, "both", c.Both, "only_code", c.OnlyCode,
		"only_app", c.OnlyApp)
	return s.write(env, b)
}

// visit returns what was seen in the running system or, when it is nil, why.
func (s brainStage) visit(env pipeline.StageEnv) (*live.Result, string, error) {
	var l look
	if err := readJSONFile(env.InputPath(lookArtifact()), &l); err != nil {
		return nil, "", err
	}
	if l.App == nil {
		return nil, l.Why, nil
	}
	if err := s.hidden.hideSeen(l.App); err != nil {
		return nil, "", fmt.Errorf("cli: brain: %w", err)
	}
	return l.App, "", nil
}

func (s brainStage) write(env pipeline.StageEnv, b *bto.Brain) error {
	data, err := bto.Encode(b)
	if err != nil {
		return fmt.Errorf("cli: brain: %w", err)
	}
	if err := os.WriteFile(env.OutputPath(s.file), data, 0o600); err != nil {
		return fmt.Errorf("cli: brain: write: %w", err)
	}
	if !s.html {
		return nil
	}
	page, err := guide.HTML(b)
	if err != nil {
		return fmt.Errorf("cli: brain: page: %w", err)
	}
	if err := os.WriteFile(env.OutputPath(s.file+brainPageExt), page, 0o600); err != nil {
		return fmt.Errorf("cli: brain: write page: %w", err)
	}
	return nil
}

// brainStages returns the stages of the brain: the reading of the code, the visit to the running system and the brain
// that joins them.
func brainStages(req GenerateRequest, name string) (read brainStage, visit lookStage, whole brainStage) {
	hidden := hider{exclude: req.Config.ExcludePaths, decisions: decisionsPath(req)}
	whole = brainStage{stage: brainStageName, file: brainFile, seen: true, name: name, lang: req.Config.Language,
		html: req.HTML, hidden: hidden}
	read = whole
	read.stage, read.file, read.seen = readStageName, codeBrainFile, false
	visit = lookStage{app: req.App, users: seed.UsersArtifact(), hidden: hidden, chrome: req.Chrome,
		limit: time.Duration(req.Config.Explore.TimeoutMinutes) * time.Minute}
	return read, visit, whole
}

// projectName is the last segment of the repository, without ".git": the brain names the project without
// carrying the local path or the credentials of the URL.
func projectName(repo string) string {
	name := path.Base(strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git"))
	if name == "." || name == "/" {
		return ""
	}
	return name
}

// brainPath is the path of a file of a brain stage in the workspace, or empty when the run did not write it.
func brainPath(workspace, stage, name string) string {
	p := filepath.Join(workspace, stage, name)
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

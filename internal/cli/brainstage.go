package cli

import (
	"context"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/brain"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// brainStageName is the stage that packs the brain of the system after the review.
const brainStageName = "brain"

// brainArtifact is brain/brain.bto, the brain of the published model.
func brainArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: brainStageName, Name: brain.FileName, FormatVersion: 1}
}

// brainHTMLArtifact is brain/brain.html, the HTML page of the brain.
func brainHTMLArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: brainStageName, Name: brain.HTMLFileName, FormatVersion: 1}
}

// brainStage packs the published model and the access found by the exploration into a .bto file that any
// LLM or chatbot can query and, when asked, into an HTML page. It reads only saved artifacts, so it never starts
// the system. Asking for the page or not changes its outputs, so the pipeline runs the stage again.
type brainStage struct {
	// html also writes brain/brain.html.
	html bool
	// lang is the language of the texts of the page.
	lang string
	// exclude are the exclude_paths of config.yml: the brain does not name them.
	exclude []string
}

var (
	_ pipeline.Stage      = brainStage{}
	_ pipeline.Standalone = brainStage{}
)

func (brainStage) Name() string { return brainStageName }

// Standalone keeps a run whose only work is the brain from starting the system.
func (brainStage) Standalone() bool { return true }

func (brainStage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{publishedArtifact(), reviewReportArtifact(), modelArtifact(model.ManifestFileName),
		explore.ReportArtifact(), ingest.IdentityArtifact()}
}

func (s brainStage) Outputs() []pipeline.ArtifactRef {
	if s.html {
		return []pipeline.ArtifactRef{brainArtifact(), brainHTMLArtifact()}
	}
	return []pipeline.ArtifactRef{brainArtifact()}
}

// Run builds the brain and writes brain/brain.bto, and brain/brain.html when asked.
func (s brainStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	m, private, err := brainModel(ctx, env, s.exclude)
	if err != nil {
		return err
	}
	var id ingest.Identity
	if err := readJSONFile(env.InputPath(ingest.IdentityArtifact()), &id); err != nil {
		return err
	}
	var rep explore.Report
	if err := readJSONFile(env.InputPath(explore.ReportArtifact()), &rep); err != nil {
		return err
	}
	// The report of the exploration names every route that it knew, the private ones too.
	rep.Routes = slices.DeleteFunc(rep.Routes, func(r explore.RouteReport) bool {
		return private[brain.NormalizeRoute(r.Route)]
	})
	g := brain.Build(brainInput(m, id, rep))
	data, err := brain.Encode(g)
	if err != nil {
		return err
	}
	if err := os.WriteFile(env.OutputPath(brain.FileName), data, 0o600); err != nil {
		return fmt.Errorf("cli: brain: write: %w", err)
	}
	if s.html {
		page, err := brain.HTML(g, s.lang)
		if err != nil {
			return err
		}
		if err := os.WriteFile(env.OutputPath(brain.HTMLFileName), page, 0o600); err != nil {
			return fmt.Errorf("cli: brain: write page: %w", err)
		}
	}
	env.Logger.InfoContext(ctx, "brain written", "bytes", len(data), "screens", len(m.Screens))
	return nil
}

// brainInput gathers what the brain is built from.
func brainInput(m *model.Model, id ingest.Identity, rep explore.Report) brain.Input {
	in := brain.Input{Model: m, Project: brain.Project{Name: projectName(id.RepoID), Commit: id.SHA,
		AnalysisKey: id.Key, Tool: id.ToolVersion}}
	for _, c := range m.Components {
		in.Project.Languages = addLanguage(in.Project.Languages, c.Language)
	}
	for _, r := range rep.Routes {
		access := make(map[string]string, len(r.Access))
		for role, a := range r.Access {
			access[role] = string(a)
		}
		in.Routes = append(in.Routes, brain.RouteAccess{Route: r.Route, Status: string(r.Status), Linked: r.Linked,
			Access: access, External: r.External, LoginRequired: r.LoginRequired})
	}
	for _, c := range rep.Coverage {
		in.Coverage = append(in.Coverage, brain.Coverage{Role: c.Role, Known: c.Known, Reached: c.Reached,
			Percent: c.Percent})
	}
	for _, c := range rep.Content {
		in.Untrusted = append(in.Untrusted, brain.Untrusted{Route: c.Route, Text: c.Text})
	}
	return in
}

func addLanguage(list []string, lang string) []string {
	for _, l := range list {
		if l == lang {
			return list
		}
	}
	return append(list, lang)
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

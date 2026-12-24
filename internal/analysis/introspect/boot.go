package introspect

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/pipeline"
)

// adapters returns the adapters whose commands run in this stage.
func (s *Stage) adapters() []adapter.Adapter {
	if !s.boot && !s.opts.AfterBoot {
		return s.opts.Adapters
	}
	return slices.DeleteFunc(slices.Clone(s.opts.Adapters), func(a adapter.Adapter) bool {
		return a.Introspection != nil && a.Introspection.StartsApplication != s.boot
	})
}

// bootArtifacts are the outputs of the boot stage: facts, report and evidence.
func bootArtifacts() []pipeline.ArtifactRef { return NewBootStage(StageOptions{}).Outputs() }

// addBoot adds to res what the boot stage found: the facts and their evidence, and the report of the components that it
// listed or tried to list.
func addBoot(env pipeline.StageEnv, res *Result) error {
	refs := bootArtifacts()
	facts, err := analysis.ReadFacts(env.InputPath(refs[0]))
	if err != nil {
		return err
	}
	res.Facts = append(res.Facts, facts...)
	data, err := os.ReadFile(env.InputPath(refs[1]))
	if err != nil {
		return fmt.Errorf("introspect: read the report of the start: %w", err)
	}
	var rep struct {
		Components []ComponentReport `json:"components"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return fmt.Errorf("introspect: decode the report of the start: %w", err)
	}
	for _, c := range rep.Components {
		i := slices.IndexFunc(res.Report, func(r ComponentReport) bool { return r.Component == c.Component })
		if i >= 0 && (c.Origin == OriginIntrospection || c.Error != "") {
			res.Report[i] = c
		}
	}
	return addOutputs(env.InputPath(refs[2]), res)
}

// addOutputs adds the files of an evidence folder to the outputs of res.
func addOutputs(dir string, res *Result) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		res.Outputs = append(res.Outputs, Output{Name: filepath.ToSlash(name), Data: data})
		return nil
	})
	if err != nil {
		return fmt.Errorf("introspect: read the evidence of the start: %w", err)
	}
	return nil
}

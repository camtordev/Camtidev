package cli

import (
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/regen"
)

// regenStage returns the planning stage of the run, with the previous analysis of the repository from the
// index of the cache (HU-REG-02). An index that cannot be read only gives a full regeneration.
func (g *LocalGenerator) regenStage(req GenerateRequest, id ingest.Identity) regenStage {
	st := regenStage{repo: req.Path, sha: id.SHA, dirty: !id.Reproducible, force: req.Force}
	idx, err := regen.OpenIndex(g.deps.CacheDir)
	if err != nil {
		g.deps.Logger.Warn("regeneration index not opened", "error", err)
		return st
	}
	prev, ok, err := idx.Previous(id.RepoID, id.Key)
	if err != nil {
		g.deps.Logger.Warn("regeneration index not read", "error", err)
		return st
	}
	if !ok {
		return st
	}
	ws, err := pipeline.DefaultWorkspace(g.deps.CacheDir, prev.Key)
	if err != nil {
		return st
	}
	st.previous = &prev
	st.prevDir = ws.StageDir(modelStageName)
	return st
}

// record adds the analysis to the index of the cache, so the next one of the repository can reuse its model.
func (g *LocalGenerator) record(id ingest.Identity) {
	if g.deps.Launcher == nil {
		return
	}
	idx, err := regen.OpenIndex(g.deps.CacheDir)
	if err == nil {
		err = idx.Record(id.RepoID, regen.Entry{SHA: id.SHA, Key: id.Key})
	}
	if err != nil {
		g.deps.Logger.Warn("analysis not recorded for regeneration", "error", err)
	}
}

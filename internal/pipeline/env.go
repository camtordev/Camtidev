package pipeline

import (
	"log/slog"
	"path/filepath"
)

// StageEnv is what a stage receives to run.
type StageEnv struct {
	// Dir is the stage directory. It is empty when Run starts (CA-ORQ-03.2).
	Dir string
	// Logger writes to the injected logger and to the stage log file, with the attribute stage=<name>.
	Logger *slog.Logger
	// Workspace is the workspace of the run, to locate input artifacts.
	Workspace Workspace
}

// OutputPath returns where the stage writes the output artifact name (slash-separated).
func (e StageEnv) OutputPath(name string) string {
	return filepath.Join(e.Dir, filepath.FromSlash(name))
}

// InputPath returns where the stage reads the input artifact ref. The orchestrator has already checked that
// it exists with the expected format version and hash.
func (e StageEnv) InputPath(ref ArtifactRef) string {
	return e.Workspace.ArtifactPath(ref)
}

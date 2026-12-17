package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// statusFile is the name of the run status file at the workspace root.
const statusFile = "run.json"

// Workspace is the directory of one analysis key, outside the dev repository.
type Workspace struct {
	root string
}

// NewWorkspace returns the workspace rooted at root. The directory is created when the pipeline runs.
func NewWorkspace(root string) (Workspace, error) {
	if root == "" {
		return Workspace{}, fmt.Errorf("%w: empty workspace root", ErrInvalidConfig)
	}
	return Workspace{root: filepath.Clean(root)}, nil
}

// DefaultWorkspace returns <cacheDir>/bunji/<analysisKey>. The CLI passes os.UserCacheDir as cacheDir.
func DefaultWorkspace(cacheDir func() (string, error), analysisKey string) (Workspace, error) {
	if err := validateAnalysisKey(analysisKey); err != nil {
		return Workspace{}, err
	}
	base, err := cacheDir()
	if err != nil {
		return Workspace{}, fmt.Errorf("pipeline: user cache dir: %w", err)
	}
	return NewWorkspace(filepath.Join(base, "bunji", analysisKey))
}

// Root returns the workspace directory.
func (w Workspace) Root() string { return w.root }

// AnalysisKey returns the analysis key of the workspace: the name of its directory.
func (w Workspace) AnalysisKey() string { return filepath.Base(w.root) }

// StageDir returns the directory holding the artifacts of stage.
func (w Workspace) StageDir(stage string) string { return filepath.Join(w.root, stage) }

// LogPath returns the log file of stage (CA-ORQ-01.2).
func (w Workspace) LogPath(stage string) string { return filepath.Join(w.root, logsDir, stage+".log") }

// StatusPath returns the path of run.json.
func (w Workspace) StatusPath() string { return filepath.Join(w.root, statusFile) }

// ArtifactPath returns the path of an artifact on disk.
func (w Workspace) ArtifactPath(ref ArtifactRef) string {
	return filepath.Join(w.StageDir(ref.Stage), filepath.FromSlash(ref.Name))
}

func (w Workspace) manifestPath(stage string) string {
	return filepath.Join(w.StageDir(stage), manifestFile)
}

// Forget removes the manifest of every stage, so the next run ignores the cache and runs every stage again
// (CA-REG-01.2). The artifacts stay until each stage starts from a clean directory.
func (w Workspace) Forget() error {
	entries, err := os.ReadDir(w.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("pipeline: read workspace: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		err := os.Remove(w.manifestPath(e.Name()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("pipeline: forget %s: %w", e.Name(), err)
		}
	}
	return nil
}

// ReadStatus reads run.json, as the `status` command does. It fails with ErrNoStatus when there is none.
func (w Workspace) ReadStatus(ctx context.Context) (RunStatus, error) {
	if err := ctx.Err(); err != nil {
		return RunStatus{}, fmt.Errorf("pipeline: read status: %w", err)
	}
	data, err := os.ReadFile(w.StatusPath())
	if errors.Is(err, fs.ErrNotExist) {
		return RunStatus{}, fmt.Errorf("%w: %s", ErrNoStatus, w.StatusPath())
	}
	if err != nil {
		return RunStatus{}, fmt.Errorf("pipeline: read status: %w", err)
	}
	var st RunStatus
	if err := json.Unmarshal(data, &st); err != nil {
		return RunStatus{}, fmt.Errorf("pipeline: decode %s: %w", w.StatusPath(), err)
	}
	return st, nil
}

func (w Workspace) writeStatus(st RunStatus) error {
	return writeJSONAtomic(w.StatusPath(), st)
}

// writeJSONAtomic writes v as indented JSON through a temporary file and a rename, so readers never see a
// partial file.
func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("pipeline: encode %s: %w", path, err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("pipeline: create dir for %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("pipeline: temp file for %s: %w", path, err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("pipeline: write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("pipeline: rename %s: %w", path, err)
	}
	return nil
}

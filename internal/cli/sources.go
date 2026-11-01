package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/telemetry"
)

// workspacesDir is the folder under the user cache that holds one workspace per analysis key, as
// pipeline.DefaultWorkspace builds it.
const workspacesDir = "camtidev"

// WorkspaceStatus is the StatusSource of the CLI: the run.json of the most recent run among the
// workspaces in the user cache.
type WorkspaceStatus struct {
	// CacheDir returns the user cache folder; os.UserCacheDir in production.
	CacheDir func() (string, error)
}

// Status returns the run that started last; ErrNoData when no workspace has a run.json.
func (s WorkspaceStatus) Status(ctx context.Context) (pipeline.RunStatus, error) {
	var latest *pipeline.RunStatus
	err := eachWorkspace(s.CacheDir, func(ws pipeline.Workspace) error {
		st, err := ws.ReadStatus(ctx)
		if errors.Is(err, pipeline.ErrNoStatus) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("cli: read %s: %w", ws.StatusPath(), err)
		}
		if latest == nil || st.StartedAt.After(latest.StartedAt) ||
			(st.StartedAt.Equal(latest.StartedAt) && st.RunID > latest.RunID) {
			latest = &st
		}
		return nil
	})
	if err != nil {
		return pipeline.RunStatus{}, err
	}
	if latest == nil {
		return pipeline.RunStatus{}, ErrNoData
	}
	return *latest, nil
}

// WorkspaceCost is the CostSource of the CLI: the usage recorded in every workspace of the user
// cache, aggregated by stage, session and day.
type WorkspaceCost struct {
	// CacheDir returns the user cache folder; os.UserCacheDir in production.
	CacheDir func() (string, error)
}

// Cost aggregates the usage files of every workspace; ErrNoData when there is no record.
func (s WorkspaceCost) Cost(ctx context.Context) (telemetry.CostReport, error) {
	var records []telemetry.UsageRecord
	err := eachWorkspace(s.CacheDir, func(ws pipeline.Workspace) error {
		recs, err := telemetry.NewFileStore(filepath.Join(ws.Root(), telemetry.UsageFileName)).Load(ctx)
		if err != nil {
			return fmt.Errorf("cli: read usage of %s: %w", ws.Root(), err)
		}
		records = append(records, recs...)
		return nil
	})
	if err != nil {
		return telemetry.CostReport{}, err
	}
	if len(records) == 0 {
		return telemetry.CostReport{}, ErrNoData
	}
	return telemetry.Aggregate(records), nil
}

// eachWorkspace calls fn for every folder of the cache whose name is a valid analysis key.
func eachWorkspace(cacheDir func() (string, error), fn func(pipeline.Workspace) error) error {
	if cacheDir == nil {
		cacheDir = os.UserCacheDir
	}
	base, err := cacheDir()
	if err != nil {
		return fmt.Errorf("cli: user cache dir: %w", err)
	}
	entries, err := os.ReadDir(filepath.Join(base, workspacesDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cli: list workspaces: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		ws, err := pipeline.DefaultWorkspace(func() (string, error) { return base, nil }, e.Name())
		if err != nil {
			continue
		}
		if err := fn(ws); err != nil {
			return err
		}
	}
	return nil
}

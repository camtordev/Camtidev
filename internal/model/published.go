package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// BlockedFileName is the file of the published model with the routes the replica must not show.
const BlockedFileName = "blocked.json"

// BlockedRoute is a screen the dev hid, or that was hidden for its errors (CA-REV-01.3).
type BlockedRoute struct {
	// Route is the route pattern, with "{id}" for the data segments.
	Route  string `json:"route"`
	Method string `json:"method"`
	// Title is the title of the screen, so the agent can say it is not available without describing
	// it (CA-AGE-05.1).
	Title string `json:"title,omitempty"`
}

// Blocked is blocked.json.
type Blocked struct {
	FormatVersion int            `json:"formatVersion"`
	Routes        []BlockedRoute `json:"routes"`
}

// WriteBlocked writes blocked.json in dir.
func WriteBlocked(ctx context.Context, dir string, routes []BlockedRoute) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if routes == nil {
		routes = []BlockedRoute{}
	}
	data, err := json.MarshalIndent(Blocked{FormatVersion: 1, Routes: routes}, "", "  ")
	if err != nil {
		return fmt.Errorf("model: encode %s: %w", BlockedFileName, err)
	}
	if err := os.WriteFile(filepath.Join(dir, BlockedFileName), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("model: write %s: %w", BlockedFileName, err)
	}
	return nil
}

// ReadBlocked reads blocked.json of dir; a model without the file blocks nothing.
func ReadBlocked(ctx context.Context, dir string) ([]BlockedRoute, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, BlockedFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("model: read %s: %w", BlockedFileName, err)
	}
	var b Blocked
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("model: decode %s: %w", BlockedFileName, err)
	}
	return b.Routes, nil
}

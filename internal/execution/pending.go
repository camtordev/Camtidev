package execution

import (
	"path/filepath"
	"slices"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/pipeline"
)

// PendingFile lists what the dev must review because of how the system was started.
const PendingFile = "pending.json"

// PendingItem is one thing the review must show (HU-REV-03).
type PendingItem struct {
	// Type is hardcoded_api_url or undeclared_process.
	Type string `json:"type"`
	// Component is the component the item refers to.
	Component string `json:"component"`
	// Detail is the origin that was replaced.
	Detail string `json:"detail,omitempty"`
	// Hint says how to declare an undeclared process (CA-EJE-07.3).
	Hint string `json:"hint,omitempty"`
}

// PendingArtifact is pending.json, the items for the review.
func PendingArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: PendingFile, FormatVersion: 1}
}

// writePending saves the items of rc: an API origin written in the code and replaced in the built files
// (CA-EJE-08.3). The same-origin marker is not an item. The file always exists, possibly as an empty list.
func writePending(dir string, rc recipe.Recipe) error { return writePendingWith(dir, rc, nil) }

// writePendingWith is writePending plus the background processes the detection could not determine.
func writePendingWith(dir string, rc recipe.Recipe, undeclared []cascade.Undeclared) error {
	items := []PendingItem{}
	for _, c := range rc.Components {
		for _, origin := range c.StripOrigins {
			if origin != cascade.SameOriginMarker && !slices.ContainsFunc(items, func(i PendingItem) bool {
				return i.Component == c.Name && i.Detail == origin
			}) {
				items = append(items, PendingItem{Type: "hardcoded_api_url", Component: c.Name, Detail: origin})
			}
		}
	}
	for _, u := range undeclared {
		items = append(items, PendingItem{Type: u.Type, Component: u.Component, Hint: u.Hint})
	}
	return writeJSON(filepath.Join(dir, PendingFile), items)
}

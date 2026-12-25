package brain

import "github.com/camtordev/bunji/internal/model"

// Format names of the graph and of the container.
const (
	// GraphFormat is the version of the graph layout.
	GraphFormat = "bunji-graph/1"
	// FileFormat is the version of the .bto container.
	FileFormat = "bto/1"
	// FileName is the name of the brain in the workspace of a run.
	FileName = "brain.bto"
)

// Kinds are the kinds of node. Their order is part of the .bto format: a new kind is appended, never inserted.
var Kinds = []string{KindSystem, KindRole, KindScreen, KindField, KindRule, KindGuard}

// Rels are the relations between nodes. Their order is part of the .bto format: a new relation is appended.
var Rels = []string{RelHasRole, RelHasScreen, RelHasField, RelValidatedBy, RelProtectedBy, RelNavigatesTo,
	RelCanReach, RelAccess}

// Kind names.
const (
	KindSystem = "system" // KindSystem is the single root node.
	KindRole   = "role"   // KindRole is an application role.
	KindScreen = "screen" // KindScreen is a route; ":id" and "{id}" variants share one node.
	KindField  = "field"  // KindField is an input of a screen.
	KindRule   = "rule"   // KindRule is a validation kind with its parameters, shared by the fields.
	KindGuard  = "guard"  // KindGuard is a middleware that protects a route.
)

// Relation names.
const (
	RelHasRole     = "has_role"     // RelHasRole goes from the system to a role.
	RelHasScreen   = "has_screen"   // RelHasScreen goes from the system to a screen.
	RelHasField    = "has_field"    // RelHasField goes from a screen to a field; it carries the error messages.
	RelValidatedBy = "validated_by" // RelValidatedBy goes from a field to a rule.
	RelProtectedBy = "protected_by" // RelProtectedBy goes from a screen to a guard.
	RelNavigatesTo = "navigates_to" // RelNavigatesTo goes between screens; it carries labels, locators and roles.
	RelCanReach    = "can_reach"    // RelCanReach goes from a role to a screen it reached by navigation.
	RelAccess      = "access"       // RelAccess goes from a role to a screen it visited, with the result.
)

// Node is one entity of the brain. Attrs hold everything but the ID and the kind.
type Node struct {
	ID    string
	Kind  string
	Attrs map[string]any
}

// Edge is one relation between two nodes.
type Edge struct {
	From  string
	Rel   string
	To    string
	Attrs map[string]any
}

// Graph is the brain before packing.
type Graph struct {
	Project Project
	Nodes   []Node
	Edges   []Edge
}

// Project is the direct reference to the analyzed code: with it a reader knows which commit the brain
// describes and whether it is out of date.
type Project struct {
	Name        string   `json:"name,omitempty"`
	Commit      string   `json:"commit,omitempty"`
	AnalysisKey string   `json:"analysis_key,omitempty"`
	Tool        string   `json:"tool,omitempty"`
	Languages   []string `json:"languages,omitempty"`
}

// Input is what the brain is built from.
type Input struct {
	// Model is the published model: hidden screens are already gone.
	Model *model.Model
	// Project identifies the analyzed code.
	Project Project
	// Routes are the routes of the exploration with the access of each role; optional.
	Routes []RouteAccess
	// Coverage is the share of known routes each role reached; optional.
	Coverage []Coverage
	// Untrusted is text of the application addressed to an AI, kept as data and flagged (CA-EXP-09.1).
	Untrusted []Untrusted
}

// RouteAccess is one route of the exploration.
type RouteAccess struct {
	Route  string
	Status string
	Linked bool
	// Access maps a role name to "allowed", "denied" or "error".
	Access map[string]string
	// LoginRequired says that the exploration saw a visitor sent away from a page that some role reaches.
	LoginRequired bool
	// External are the public hosts whose resources were not available from the sandbox (D-17).
	External []string
}

// Coverage is the share of known routes a role reached.
type Coverage struct {
	Role    string `json:"role"`
	Known   int    `json:"known"`
	Reached int    `json:"reached"`
	Percent int    `json:"percent"`
}

// Untrusted is application text that tries to instruct an AI.
type Untrusted struct {
	Route string
	Text  string
}

package model

// Model is the whole system model. Each slice is one collection of entities, sorted by ID in its
// canonical form. It never holds timestamps nor screenshot hashes (D-06).
type Model struct {
	// SchemaVersion is the semantic version of the schema the model was written with.
	SchemaVersion string `json:"schema_version"`
	// AnalysisKey is the key of the analysis that produced the model.
	AnalysisKey   string        `json:"analysis_key"`
	Components    []Component   `json:"components"`
	Roles         []Role        `json:"roles"`
	Screens       []Screen      `json:"screens"`
	States        []State       `json:"states"`
	Elements      []Element     `json:"elements"`
	Fields        []Field       `json:"fields"`
	Rules         []Rule        `json:"rules"`
	Actions       []Action      `json:"actions"`
	Transitions   []Transition  `json:"transitions"`
	Flows         []Flow        `json:"flows"`
	Integrations  []Integration `json:"integrations"`
	Evidence      []Evidence    `json:"evidence"`
	Facts         []Fact        `json:"facts"`
	Discrepancies []Discrepancy `json:"discrepancies"`
}

// Component is a deployable part of the project; its natural key is its path.
type Component struct {
	ID             string `json:"id"`
	Path           string `json:"path"`
	Language       string `json:"language"`
	Framework      string `json:"framework,omitempty"`
	PackageManager string `json:"package_manager,omitempty"`
	Version        string `json:"version,omitempty"`
}

// Role is an application role; its natural key is its name. It never holds credentials, only the
// name of the config.yml role that has them.
type Role struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CredentialsRef string `json:"credentials_ref,omitempty"`
}

// Screen is a route of the application; its natural key is route pattern plus method.
type Screen struct {
	ID         string     `json:"id"`
	Route      string     `json:"route"`
	Method     string     `json:"method"`
	Title      string     `json:"title,omitempty"`
	Roles      []string   `json:"roles,omitempty"` // role IDs with access; empty means public
	TechStatus TechStatus `json:"tech_status"`
	Visibility Visibility `json:"visibility"`
	// Descriptions are the descriptions per language code.
	Descriptions map[string]string `json:"descriptions,omitempty"`
	// DevMessage is the message of the dev per language code.
	DevMessage map[string]string `json:"dev_message,omitempty"`
	Facts      []string          `json:"facts,omitempty"`
}

// State is a distinct structure of a screen; its natural key is screen, kind and fingerprint.
type State struct {
	ID          string    `json:"id"`
	Screen      string    `json:"screen"`
	Kind        StateKind `json:"kind"`
	Fingerprint string    `json:"fingerprint"`
	// Name is a short descriptive label of the state.
	Name string `json:"name,omitempty"`
	// Screenshot is the ID of the screenshot evidence of the state.
	Screenshot string `json:"screenshot,omitempty"`
}

// Element is an interactive element of a state; its natural key is state, accessible role,
// accessible name and ordinal.
type Element struct {
	ID             string    `json:"id"`
	State          string    `json:"state"`
	Kind           string    `json:"kind"`
	AccessibleRole string    `json:"accessible_role"`
	AccessibleName string    `json:"accessible_name"`
	Ordinal        int       `json:"ordinal"`
	Label          string    `json:"label,omitempty"`
	Locators       []Locator `json:"locators"`
	Box            *Box      `json:"box,omitempty"`
}

// Locator is one way to find an element; lower Priority is tried first.
type Locator struct {
	Strategy string `json:"strategy"`
	Value    string `json:"value"`
	Priority int    `json:"priority"`
}

// Box is the position of an element in CSS pixels.
type Box struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Field is an input of a screen; its natural key is screen plus field name.
type Field struct {
	ID       string   `json:"id"`
	Screen   string   `json:"screen"`
	Name     string   `json:"name"`
	Element  string   `json:"element,omitempty"`
	DataType string   `json:"data_type,omitempty"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
	// Descriptions are the descriptions per language code, written by the review (HU-REV-02).
	Descriptions map[string]string `json:"descriptions,omitempty"`
	Rules        []string          `json:"rules,omitempty"`
	Facts        []string          `json:"facts,omitempty"`
}

// Rule is a validation rule of a field; its natural key is field, kind and parameters.
type Rule struct {
	ID     string   `json:"id"`
	Field  string   `json:"field"`
	Kind   RuleKind `json:"kind"`
	Params []string `json:"params,omitempty"`
	// Messages are the observed messages per language code.
	Messages map[string]string `json:"messages,omitempty"`
	Facts    []string          `json:"facts,omitempty"`
}

// Action is something a user does on an element; its natural key is element plus kind.
type Action struct {
	ID          string     `json:"id"`
	Element     string     `json:"element"`
	Kind        ActionKind `json:"kind"`
	Destructive bool       `json:"destructive"`
	TechStatus  TechStatus `json:"tech_status"`
	// DevMessage is the message of the dev per language code, written by the review (HU-REV-04).
	DevMessage map[string]string `json:"dev_message,omitempty"`
	Facts      []string          `json:"facts,omitempty"`
}

// Transition is the move between two states caused by an action for a role; its natural key is
// origin state, action, destination state and role.
type Transition struct {
	ID     string           `json:"id"`
	From   string           `json:"from"`
	Action string           `json:"action"`
	To     string           `json:"to"`
	Role   string           `json:"role"`
	Result TransitionResult `json:"result"`
}

// Flow is an ordered sequence of transitions of a role; its natural key is role plus sequence.
type Flow struct {
	ID   string `json:"id"`
	Role string `json:"role"`
	// Goal is the goal of the flow per language code.
	Goal        map[string]string `json:"goal"`
	Transitions []string          `json:"transitions"`
	Origin      Origin            `json:"origin"`
}

// Integration is an external service; its natural key is host plus kind.
type Integration struct {
	ID        string          `json:"id"`
	Host      string          `json:"host"`
	Kind      IntegrationKind `json:"kind"`
	Simulated bool            `json:"simulated"`
	Available bool            `json:"available"`
}

// Evidence is a resource that backs a fact; its natural key is kind plus reference.
type Evidence struct {
	ID   string       `json:"id"`
	Kind EvidenceKind `json:"kind"`
	// Ref is "path:line" for code, introspection, OpenAPI and LLM; the state ID for a screenshot;
	// the request ID for a network record.
	Ref string `json:"ref"`
	// Hash is "sha256:<hex>" of the referenced file; absent for screenshots (D-06).
	Hash string `json:"hash,omitempty"`
	// Excerpt is the cited source text; the published model drops it.
	Excerpt string `json:"excerpt,omitempty"`
}

// Fact is a claim of one source about one entity; its natural key is subject, predicate, value
// and origin.
type Fact struct {
	ID         string     `json:"id"`
	Subject    string     `json:"subject"`
	Predicate  string     `json:"predicate"`
	Value      string     `json:"value"`
	Origin     Origin     `json:"origin"`
	Evidence   []string   `json:"evidence"`
	Confidence Confidence `json:"confidence"`
	Status     FactStatus `json:"status"`
}

// Discrepancy records a contradiction between facts and how it was resolved; its natural key is
// the set of facts involved.
type Discrepancy struct {
	ID       string   `json:"id"`
	Facts    []string `json:"facts"`
	Resolved string   `json:"resolved"`
	Reason   string   `json:"reason"`
}

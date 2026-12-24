package model

// Origin is the source that asserted a fact.
type Origin string

// Sources of facts, from highest to lowest rank (HU-MOD-02).
const (
	// OriginSandbox is an observation in the running sandbox.
	OriginSandbox Origin = "sandbox"
	// OriginIntrospection is the introspection of the framework (routes, models, validators).
	OriginIntrospection Origin = "introspection"
	// OriginOpenAPI is an OpenAPI document of the project.
	OriginOpenAPI Origin = "openapi"
	// OriginStatic is the static analysis of the source code.
	OriginStatic Origin = "static"
	// OriginLLM is the LLM extractor.
	OriginLLM Origin = "llm"
)

// Rank returns the rank of the origin: higher wins a reconciliation. An unknown origin ranks 0.
func (o Origin) Rank() int {
	switch o {
	case OriginSandbox:
		return 5
	case OriginIntrospection:
		return 4
	case OriginOpenAPI:
		return 3
	case OriginStatic:
		return 2
	case OriginLLM:
		return 1
	default:
		return 0
	}
}

// Confidence is how much a fact can be trusted, derived from its sources.
type Confidence string

// Confidence levels.
const (
	// ConfidenceHigh is an observation or introspection, or two distinct confirming sources.
	ConfidenceHigh Confidence = "high"
	// ConfidenceMedium is a single OpenAPI or static analysis source.
	ConfidenceMedium Confidence = "medium"
	// ConfidenceLow is the LLM extractor alone.
	ConfidenceLow Confidence = "low"
)

// FactStatus says whether a fact holds or lost a reconciliation.
type FactStatus string

// Fact statuses.
const (
	// FactCurrent is a fact whose value is the reconciled value.
	FactCurrent FactStatus = "current"
	// FactConflict is a fact contradicted by a higher-ranked one; it stays as evidence.
	FactConflict FactStatus = "conflict"
)

// EvidenceKind is the kind of resource an evidence points to.
type EvidenceKind string

// Evidence kinds.
const (
	// EvidenceCode is a file and line of the source copy ("path:line").
	EvidenceCode EvidenceKind = "code"
	// EvidenceScreenshot is the capture of a state, referenced by state ID; its hash lives in
	// evidence-index.json, outside the canonical model (D-06).
	EvidenceScreenshot EvidenceKind = "screenshot"
	// EvidenceNetwork is a recorded request, referenced by request ID.
	EvidenceNetwork EvidenceKind = "network"
	// EvidenceIntrospection is a file and line of an introspection output in the evidence folder.
	EvidenceIntrospection EvidenceKind = "introspection"
	// EvidenceOpenAPI is a file and line of an OpenAPI document of the source copy.
	EvidenceOpenAPI EvidenceKind = "openapi"
	// EvidenceLLM is the file and line of the source copy the LLM extractor read.
	EvidenceLLM EvidenceKind = "llm"
)

// Visibility is the decision of the dev about a screen (HU-REV-01).
type Visibility string

// Visibility values.
const (
	// VisibilityVisible is a screen shown normally.
	VisibilityVisible Visibility = "visible"
	// VisibilityWarning is a screen shown with a warning.
	VisibilityWarning Visibility = "warning"
	// VisibilityInDevelopment is a screen shown as in development.
	VisibilityInDevelopment Visibility = "in_development"
	// VisibilityHidden is a screen that never reaches the client nor the agent answers.
	VisibilityHidden Visibility = "hidden"
)

// TechStatus is the technical status of a screen or action as observed.
type TechStatus string

// Technical statuses.
const (
	// TechOK works as observed.
	TechOK TechStatus = "ok"
	// TechError failed when observed (server error, JavaScript error).
	TechError TechStatus = "error"
)

// StateKind is the kind of a state of a screen.
type StateKind string

// State kinds.
const (
	StatePage     StateKind = "page"     // StatePage is a full page.
	StateModal    StateKind = "modal"    // StateModal is a modal dialog.
	StateTab      StateKind = "tab"      // StateTab is a tab.
	StateMenu     StateKind = "menu"     // StateMenu is a menu.
	StateDropdown StateKind = "dropdown" // StateDropdown is a dropdown.
)

// ActionKind is the kind of an action on an element.
type ActionKind string

// Action kinds.
const (
	ActionClick    ActionKind = "click"    // ActionClick clicks the element.
	ActionSubmit   ActionKind = "submit"   // ActionSubmit submits a form.
	ActionNavigate ActionKind = "navigate" // ActionNavigate follows a link.
	ActionType     ActionKind = "type"     // ActionType writes into the element.
	ActionSelect   ActionKind = "select"   // ActionSelect selects an option.
)

// TransitionResult is the outcome of a transition.
type TransitionResult string

// Transition results.
const (
	// ResultSuccess is a transition that did what it meant to.
	ResultSuccess TransitionResult = "success"
	// ResultValidationError is a transition rejected by validation.
	ResultValidationError TransitionResult = "validation_error"
	// ResultServerError is a transition that failed in the server.
	ResultServerError TransitionResult = "server_error"
)

// RuleKind is the kind of a validation rule.
type RuleKind string

// Rule kinds.
const (
	RuleRequired  RuleKind = "required"  // RuleRequired needs a value.
	RuleEmail     RuleKind = "email"     // RuleEmail needs an email address.
	RuleUnique    RuleKind = "unique"    // RuleUnique needs a value not yet stored.
	RuleMin       RuleKind = "min"       // RuleMin is a minimum value.
	RuleMax       RuleKind = "max"       // RuleMax is a maximum value.
	RuleMinLength RuleKind = "minLength" // RuleMinLength is a minimum length.
	RuleMaxLength RuleKind = "maxLength" // RuleMaxLength is a maximum length.
	RulePattern   RuleKind = "pattern"   // RulePattern is a regular expression.
	RuleEnum      RuleKind = "enum"      // RuleEnum is a closed set of values.
	RuleExists    RuleKind = "exists"    // RuleExists needs a value already stored.
	RuleCustom    RuleKind = "custom"    // RuleCustom is any other rule.
)

// Valid reports whether k is a kind of the model.
func (k RuleKind) Valid() bool {
	switch k {
	case RuleRequired, RuleEmail, RuleUnique, RuleMin, RuleMax, RuleMinLength, RuleMaxLength, RulePattern, RuleEnum,
		RuleExists, RuleCustom:
		return true
	}
	return false
}

// IntegrationKind is the kind of an external integration.
type IntegrationKind string

// Integration kinds.
const (
	IntegrationOAuth    IntegrationKind = "oauth"    // IntegrationOAuth is an OAuth login.
	IntegrationPayments IntegrationKind = "payments" // IntegrationPayments is a payment gateway.
	IntegrationMaps     IntegrationKind = "maps"     // IntegrationMaps is a maps service.
	IntegrationEmail    IntegrationKind = "email"    // IntegrationEmail sends email.
	IntegrationSMS      IntegrationKind = "sms"      // IntegrationSMS sends SMS.
	IntegrationStorage  IntegrationKind = "storage"  // IntegrationStorage stores files.
	IntegrationOther    IntegrationKind = "other"    // IntegrationOther is any other service.
)

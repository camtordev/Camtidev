package analysis

import (
	"context"

	"github.com/camtordev/bunji/internal/model"
)

// FrameworkUnknown is the framework of a component whose technology has no rule: it is never guessed (CA-ANA-01.4).
const FrameworkUnknown = "desconocido"

// Kinds of component.
const (
	// KindFrontend is a part that serves a web interface.
	KindFrontend = "frontend"
	// KindBackend is a part that serves an API or renders pages on the server.
	KindBackend = "backend"
)

// Detector finds the stack of a project folder.
type Detector interface {
	// DetectStack reads the project at dir and reports its stack. It never writes to dir.
	DetectStack(ctx context.Context, dir string) (StackReport, error)
}

// StackReport is the stack found in a project.
type StackReport struct {
	// Components are the parts of the project, frontends first, then by path.
	Components []Component `json:"components"`
	// Databases are the engines found, with the file that evidences each.
	Databases []Database `json:"databases"`
	// Containers are the compose and devcontainer files of the project.
	Containers []Container `json:"containers"`
	// ServiceHints are variables whose default points to a local service (RP-15).
	ServiceHints []ServiceHint `json:"serviceHints"`
	// Mail is true when .env.example configures outgoing mail.
	Mail bool `json:"mail"`
	// Login is true when .env.example configures a login provider (OIDC, Google, GitHub, Microsoft).
	Login bool `json:"login"`
	// Storage is true when .env.example configures an S3 compatible storage.
	Storage bool `json:"storage"`
	// Redis is true when the project declares a client of Redis or keeps something in it.
	Redis bool `json:"redis,omitempty"`
	// Unknown lists the technologies without a rule, each with how to declare it.
	Unknown []Unknown `json:"unknown"`
}

// Component is one part of the project that is built and run on its own.
type Component struct {
	// Path is the folder, relative to the project root ("." for the root).
	Path string `json:"path"`
	// Language is php, java, javascript, typescript, python, ruby, go, rust, csharp or static.
	Language string `json:"language"`
	// Framework is laravel, spring, react, vue, next... or FrameworkUnknown.
	Framework string `json:"framework"`
	// Variant is the build tool of a frontend, such as vite or create-react-app; empty when there is none.
	Variant string `json:"variant,omitempty"`
	// Kind is KindFrontend or KindBackend.
	Kind string `json:"kind"`
	// PackageManager is composer, maven, gradle, npm, pnpm, yarn, pip...
	PackageManager string `json:"packageManager,omitempty"`
	// Version is the version of the framework when the manifest states it.
	Version string `json:"version,omitempty"`
	// Port is the port the component listens on by default.
	Port int `json:"port"`
	// Evidence is the file, relative to the project root, that shows the technology (CA-ANA-01.3).
	Evidence string `json:"evidence"`
	// Rule is the id of the rule that matched.
	Rule string `json:"rule"`
}

// Database is a database engine found in the project.
type Database struct {
	// Engine is postgresql, mysql, sqlite, mongodb or sqlserver.
	Engine string `json:"engine"`
	// Evidence is the file that shows it.
	Evidence string `json:"evidence"`
}

// Container is a file that describes how the project runs in containers.
type Container struct {
	// Kind is compose or devcontainer.
	Kind string `json:"kind"`
	// File is the file, relative to the project root. For a devcontainer that points to a compose file, the
	// compose file.
	File string `json:"file"`
}

// ServiceHint is an environment variable whose default points to localhost.
type ServiceHint struct {
	// Variable is the name of the variable.
	Variable string `json:"variable"`
	// Default is the local address used when the variable is not set.
	Default string `json:"default"`
	// File is the file where the default is written.
	File string `json:"file"`
}

// Unknown is a technology without a rule.
type Unknown struct {
	// Path is the folder of the component.
	Path string `json:"path"`
	// Language is the language of its manifest.
	Language string `json:"language"`
	// Evidence is the manifest.
	Evidence string `json:"evidence"`
	// Suggestion tells the dev how to declare it.
	Suggestion string `json:"suggestion"`
}

// Extractor extracts facts from the source of a project: routes, forms and validation rules (HU-ANA-04).
type Extractor interface {
	// Extract reads the project at dir, whose stack is stack, and returns its facts and the files it could not
	// read. It never writes to dir. A file that cannot be parsed does not stop the extraction (CA-ANA-04.3).
	Extract(ctx context.Context, dir string, stack StackReport) (Extraction, error)
}

// Extraction is what an Extractor found.
type Extraction struct {
	// Facts are the facts, in a deterministic order.
	Facts []Fact `json:"facts"`
	// Unparsed lists the files that could not be parsed.
	Unparsed []Unparsed `json:"unparsed"`
	// Pending lists the files left unanalyzed because the budget was reached (CA-ANA-05.3).
	Pending []string `json:"pending,omitempty"`
	// Sources reports what each source found, including its absence (CA-ANA-03.2).
	Sources []Source `json:"sources,omitempty"`
}

// Status of a Source.
const (
	// SourceImported means the source was read and its facts imported.
	SourceImported = "importado"
	// SourceAbsent means the project has no such source ("ausente").
	SourceAbsent = "ausente"
	// SourceInvalid means the source was found but discarded with a warning.
	SourceInvalid = "invalido"
)

// Source is the report of one source of facts, such as an OpenAPI document.
type Source struct {
	// Name is the kind of source, such as "openapi".
	Name string `json:"name"`
	// File is the file, relative to the project root, when there is one.
	File string `json:"file,omitempty"`
	// Status is one of the Source constants.
	Status string `json:"status"`
	// Detail says why a source was discarded.
	Detail string `json:"detail,omitempty"`
}

// Fact is a claim about the system with the evidence that backs it; it is the model.Claim of the static source.
// Subjects are "route:<METHOD> <uri>" for a route and "field:<scope>.<name>" for a field, where scope is the class
// or component that declares it; predicates follow the vocabulary of the model: "rule:<kind>", "required",
// "route", "route.middleware".
type Fact struct {
	Subject   string           `json:"subject"`
	Predicate string           `json:"predicate"`
	Value     string           `json:"value"`
	Origin    model.Origin     `json:"origin"`
	Evidence  []model.Evidence `json:"evidence"`
}

// Claim returns the claim of the fact for the model builder.
func (f Fact) Claim() model.Claim {
	return model.Claim{
		Subject: f.Subject, Predicate: f.Predicate, Value: f.Value, Origin: f.Origin, Evidence: f.Evidence,
	}
}

// Unparsed is a file the extractor could not parse.
type Unparsed struct {
	// File is the file, relative to the project root.
	File string `json:"file"`
	// Reason says why.
	Reason string `json:"reason"`
}

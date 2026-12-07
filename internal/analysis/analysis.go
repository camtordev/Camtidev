package analysis

import "context"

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

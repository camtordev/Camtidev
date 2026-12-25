package recipe

import (
	"errors"
	"maps"
	"slices"
)

// FormatVersion is the only version accepted in the version field.
const FormatVersion = 1

// FileName is the name of the recipe file, in the workspace and in the .bunji folder of the dev.
const FileName = "recipe.yml"

// Default values applied by Normalize.
const (
	// DefaultHealthPath is the health path used when the recipe declares none (CA-EJE-06.2).
	DefaultHealthPath = "/"
	// DefaultHealthTimeout is the health timeout in seconds used when the recipe declares none.
	DefaultHealthTimeout = 180
)

// Sentinel errors of the package. Callers match them with errors.Is.
var (
	// ErrInvalid reports a recipe that does not satisfy the schema.
	ErrInvalid = errors.New("recipe: invalid recipe")
	// ErrStale reports a recipe whose dependency files changed since it was saved (CA-EJE-05.3).
	ErrStale = errors.New("recipe: stale, dependency files changed")
	// ErrRead reports a recipe file that exists but cannot be read.
	ErrRead = errors.New("recipe: cannot read recipe")
)

// Method is the step of the cascade that started the system.
type Method string

// Methods of the cascade, in order (ADR-007).
const (
	// MethodCompose uses the compose file of the project (HU-EJE-01).
	MethodCompose Method = "compose"
	// MethodRailpack builds each component with Railpack (HU-EJE-02).
	MethodRailpack Method = "railpack"
)

// Recipe is the saved result of a successful start, editable by the dev.
type Recipe struct {
	Version    int               `yaml:"version" json:"version"`
	Key        string            `yaml:"key,omitempty" json:"key,omitempty"`
	LockHash   string            `yaml:"lock_hash,omitempty" json:"lock_hash,omitempty"`
	Method     Method            `yaml:"method,omitempty" json:"method,omitempty"`
	Compose    *Compose          `yaml:"compose,omitempty" json:"compose,omitempty"`
	Components []Component       `yaml:"components,omitempty" json:"components,omitempty"`
	Services   []Service         `yaml:"services,omitempty" json:"services,omitempty"`
	Gateway    *Gateway          `yaml:"gateway,omitempty" json:"gateway,omitempty"`
	Processes  []Process         `yaml:"processes,omitempty" json:"processes,omitempty"`
	Scheduler  *Scheduler        `yaml:"scheduler,omitempty" json:"scheduler,omitempty"`
	Health     Health            `yaml:"health,omitempty" json:"health,omitempty"`
	Answers    map[string]string `yaml:"answers,omitempty" json:"answers,omitempty"`
	// ColumnMapping maps "table.column" to the data generator chosen for it (HU-DAT-03), so it is not asked again.
	ColumnMapping map[string]string `yaml:"column_mapping,omitempty" json:"column_mapping,omitempty"`
}

// Compose points to the compose file of the project and its web service.
type Compose struct {
	File       string `yaml:"file" json:"file"`
	WebService string `yaml:"web_service" json:"web_service"`
	Port       int    `yaml:"port" json:"port"`
	// Framework of the application, when the project has a single server: its data and its routes are asked to the
	// web service.
	Framework string `yaml:"framework,omitempty" json:"framework,omitempty"`
	// Database is the SQL database that the file starts, when it is exactly one.
	Database *ComposeDatabase `yaml:"database,omitempty" json:"database,omitempty"`
}

// ComposeDatabase is a database service of the compose file of the project. The recipe never has its credentials.
type ComposeDatabase struct {
	Service string `yaml:"service" json:"service"`
	Engine  string `yaml:"engine" json:"engine"`
}

// GatewayName is the name of the gateway service, the single web entry of a project with a frontend and
// a backend (HU-EJE-08).
const GatewayName = "gateway"

// Gateway is the reverse proxy in front of the components. The frontend is built against the same origin and
// the gateway sends the API prefixes to the backend, so the browser needs no CORS (RP-03).
type Gateway struct {
	// Image is the proxy image, pinned by digest.
	Image string `yaml:"image" json:"image"`
	// Port is the port the gateway listens on inside its container.
	Port int `yaml:"port" json:"port"`
	// Default is the component that serves every path no route matches.
	Default string `yaml:"default" json:"default"`
	// Routes send a path prefix to a component, in order.
	Routes []Route `yaml:"routes,omitempty" json:"routes,omitempty"`
}

// Route sends the paths under Prefix to Component.
type Route struct {
	Prefix    string `yaml:"prefix" json:"prefix"`
	Component string `yaml:"component" json:"component"`
}

// Component is a buildable part of the project.
type Component struct {
	Name      string            `yaml:"name" json:"name"`
	Path      string            `yaml:"path" json:"path"`
	Language  string            `yaml:"language,omitempty" json:"language,omitempty"`
	Framework string            `yaml:"framework,omitempty" json:"framework,omitempty"`
	Image     string            `yaml:"image,omitempty" json:"image,omitempty"`
	Command   string            `yaml:"command,omitempty" json:"command,omitempty"`
	Port      int               `yaml:"port" json:"port"`
	Env       map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	BuildEnv  map[string]string `yaml:"build_env,omitempty" json:"build_env,omitempty"`
	// StripOrigins are origins removed from the compiled files after the build, so a frontend calls its API on
	// its own origin (HU-EJE-08): the marker of the API variable or a URL hardcoded in the code.
	StripOrigins []string `yaml:"strip_origins,omitempty" json:"strip_origins,omitempty"`
}

// Process sources: where the process was found.
const (
	// SourceProcfile is a line of the Procfile.
	SourceProcfile = "procfile"
	// SourceAdapter is a command the framework needs, such as the Laravel queue worker.
	SourceAdapter = "adapter"
	// SourceDeclared is a process the dev wrote in the recipe.
	SourceDeclared = "declared"
)

// Process is a background process that runs next to the web component, such as a queue consumer (HU-EJE-07). It
// starts from the image of its component with its own command.
type Process struct {
	Name      string `yaml:"name" json:"name"`
	Component string `yaml:"component" json:"component"`
	Command   string `yaml:"command" json:"command"`
	Source    string `yaml:"source,omitempty" json:"source,omitempty"`
}

// Scheduler is the command that Bunji runs in a component on every tick of its clock, such as
// "php artisan schedule:run" (D-05).
type Scheduler struct {
	Component string `yaml:"component" json:"component"`
	Command   string `yaml:"command" json:"command"`
}

// ServiceKind classifies a service.
type ServiceKind string

// Service kinds.
const (
	// KindDatabase is the database of the sandbox.
	KindDatabase ServiceKind = "database"
	// KindMail is the mail catcher.
	KindMail ServiceKind = "mail"
	// KindOther is any other service, e.g. one declared by the dev.
	KindOther ServiceKind = "other"
)

// Service is a dependency started from an official image pinned by digest.
type Service struct {
	Name        string            `yaml:"name" json:"name"`
	Kind        ServiceKind       `yaml:"kind,omitempty" json:"kind,omitempty"`
	Engine      string            `yaml:"engine,omitempty" json:"engine,omitempty"`
	Image       string            `yaml:"image" json:"image"`
	Port        int               `yaml:"port,omitempty" json:"port,omitempty"`
	Env         map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Command     []string          `yaml:"command,omitempty" json:"command,omitempty"`
	Healthcheck []string          `yaml:"healthcheck,omitempty" json:"healthcheck,omitempty"`
}

// Health tells how to decide that the system is up.
type Health struct {
	Component      string `yaml:"component,omitempty" json:"component,omitempty"`
	Path           string `yaml:"path,omitempty" json:"path,omitempty"`
	TimeoutSeconds int    `yaml:"timeout_seconds,omitempty" json:"timeout_seconds,omitempty"`
}

// Runnable reports whether the recipe describes how to start the system; a recipe with only
// answers is not runnable and only feeds the cascade.
func (r Recipe) Runnable() bool {
	switch r.Method {
	case MethodCompose:
		return r.Compose != nil
	case MethodRailpack:
		return len(r.Components) > 0
	default:
		return false
	}
}

// Normalize fills the defaults: version, health path, timeout and component.
func (r *Recipe) Normalize() {
	r.Version = FormatVersion
	if r.Health.Path == "" {
		r.Health.Path = DefaultHealthPath
	}
	if r.Health.TimeoutSeconds == 0 {
		r.Health.TimeoutSeconds = DefaultHealthTimeout
	}
	if r.Health.Component == "" {
		r.Health.Component = r.WebName()
	}
}

// WebName returns the compose service or component that serves the web interface.
func (r Recipe) WebName() string {
	if r.Health.Component != "" {
		return r.Health.Component
	}
	if r.Gateway != nil {
		return GatewayName
	}
	if r.Compose != nil {
		return r.Compose.WebService
	}
	if len(r.Components) > 0 {
		return r.Components[0].Name
	}
	return ""
}

// WebPort returns the container port of the web service or component, or 0.
func (r Recipe) WebPort() int {
	name := r.WebName()
	if r.Gateway != nil && name == GatewayName {
		return r.Gateway.Port
	}
	if r.Compose != nil && r.Compose.WebService == name {
		return r.Compose.Port
	}
	if c, ok := r.Component(name); ok {
		return c.Port
	}
	return 0
}

// Component returns the component called name.
func (r Recipe) Component(name string) (Component, bool) {
	i := slices.IndexFunc(r.Components, func(c Component) bool { return c.Name == name })
	if i < 0 {
		return Component{}, false
	}
	return r.Components[i], true
}

// Clone returns a deep copy, so a draft can change without touching the original.
func (r Recipe) Clone() Recipe {
	out := r
	if r.Compose != nil {
		c := *r.Compose
		if c.Database != nil {
			db := *c.Database
			c.Database = &db
		}
		out.Compose = &c
	}
	out.Components = make([]Component, len(r.Components))
	for i, c := range r.Components {
		c.Env = maps.Clone(c.Env)
		c.BuildEnv = maps.Clone(c.BuildEnv)
		c.StripOrigins = slices.Clone(c.StripOrigins)
		out.Components[i] = c
	}
	if r.Gateway != nil {
		g := *r.Gateway
		g.Routes = slices.Clone(g.Routes)
		out.Gateway = &g
	}
	out.Processes = slices.Clone(r.Processes)
	if r.Scheduler != nil {
		s := *r.Scheduler
		out.Scheduler = &s
	}
	out.Services = make([]Service, len(r.Services))
	for i, s := range r.Services {
		s.Env = maps.Clone(s.Env)
		s.Command = slices.Clone(s.Command)
		s.Healthcheck = slices.Clone(s.Healthcheck)
		out.Services[i] = s
	}
	out.Answers = maps.Clone(r.Answers)
	out.ColumnMapping = maps.Clone(r.ColumnMapping)
	return out
}

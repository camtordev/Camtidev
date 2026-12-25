package cascade

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Report is the stack found in a project, in the terms the cascade needs.
type Report struct {
	// Components are the buildable parts, web first.
	Components []Component
	// ComposeFile is the compose file of the project, relative to its root, or "".
	ComposeFile string
	// Databases are the database engines found, e.g. mysql.
	Databases []string
	// OldMySQL is true when a component of Node uses the package mysql, which needs sandbox.WithOldClients.
	OldMySQL bool
	// Mail is true when .env.example configures outgoing mail.
	Mail bool
	// Login is true when .env.example configures a login provider; the sandbox answers it with a simulator (HU-SIM-02).
	Login bool
	// Storage is true when .env.example configures an S3 compatible storage (HU-SIM-05).
	Storage bool
	// Redis is true when the project declares that it uses Redis (D-23).
	Redis bool
	// ServiceHints are variables whose default points to a local service (P1-H01).
	ServiceHints []ServiceHint
	// Background is the queue workers, the scheduler and the suspected processes (HU-EJE-07).
	Background Background
}

// Component is one buildable part of the project.
type Component struct {
	// Path is the directory, relative to the project root ("." for the root).
	Path string
	// Language is php, java, javascript, typescript or static.
	Language string
	// Framework is laravel, spring, vite, react, express... or "".
	Framework string
	// Port is the port the component listens on.
	Port int
	// APIVar is the build variable that holds the backend URL of a frontend, e.g. VITE_API_URL (RP-03).
	APIVar string
	// HardcodedAPI is the backend origin written in the code of a frontend that has no API variable (CA-EJE-08.3).
	HardcodedAPI string
}

// ServiceHint is an environment variable whose default points to localhost.
type ServiceHint struct {
	Variable string
	Default  string
	File     string
}

// Detect reads the stack of the project at root with the embedded rules (HU-ANA-01).
func Detect(root string) (Report, error) {
	d, err := stack.NewEmbedded()
	if err != nil {
		return Report{}, fmt.Errorf("cascade: stack rules: %w", err)
	}
	return detectWith(context.Background(), d, root)
}

// detectWith asks d for the stack and translates it: the cascade keeps its own view of a component, plus the
// two facts of a frontend that only the execution needs (the variable or the origin of its API).
func detectWith(ctx context.Context, d analysis.Detector, root string) (Report, error) {
	sr, err := d.DetectStack(ctx, root)
	if err != nil {
		return Report{}, fmt.Errorf("cascade: detect stack: %w", err)
	}
	return fromStack(root, sr), nil
}

// fromStack translates a stack report.
func fromStack(root string, sr analysis.StackReport) Report {
	rep := Report{Mail: sr.Mail, Login: sr.Login, Storage: sr.Storage, Redis: sr.Redis,
		ComposeFile: composeFile(sr.Containers)}
	for _, c := range withoutModules(root, sr.Components) {
		rep.Components = append(rep.Components, component(root, c))
		manifest := readFile(filepath.Join(root, filepath.FromSlash(c.Path)), "package.json")
		rep.OldMySQL = rep.OldMySQL || oldMySQL.MatchString(manifest) || bringsOldMySQL(root, c.Path)
	}
	for _, db := range sr.Databases {
		rep.Databases = append(rep.Databases, db.Engine)
	}
	rep.Background = detectBackground(root, rep.Components)
	slices.Sort(rep.Databases)
	for _, h := range sr.ServiceHints {
		rep.ServiceHints = append(rep.ServiceHints, ServiceHint{Variable: h.Variable, Default: h.Default, File: h.File})
	}
	return rep
}

// oldMySQL matches the package mysql in the dependencies of a package.json.
var oldMySQL = regexp.MustCompile(`"mysql"\s*:\s*"`)

// lockedMySQL matches the same package installed for another one, as the store of the sessions of wde-online-shop does,
// in the lock files of npm and of Yarn. TypeORM and Knex name it there too, without a version, as one that they
// could use.
var lockedMySQL = regexp.MustCompile(`"(?:[^"\n]*node_modules/)?mysql":\s*\{\s*"version"|(?m)^"?mysql@[^\n]*:$`)

func bringsOldMySQL(root, component string) bool {
	dir := filepath.Join(root, filepath.FromSlash(component))
	return slices.ContainsFunc([]string{npmLock, "yarn.lock"}, func(name string) bool {
		return lockedMySQL.MatchString(readFile(dir, name))
	})
}

// component translates one component: the build tool of a frontend (vite, create-react-app) is its framework
// for the cascade, and an unknown or static framework is "".
func component(root string, c analysis.Component) Component {
	out := Component{Path: c.Path, Language: c.Language, Framework: c.Framework, Port: c.Port}
	if c.Variant != "" {
		out.Framework = c.Variant
	}
	if c.Framework == analysis.FrameworkUnknown || c.Language == "static" {
		out.Framework = ""
	}
	if c.Kind == analysis.KindFrontend && c.Language != "static" {
		out.APIVar = apiVariable(root, c.Path)
		if out.APIVar == "" {
			out.HardcodedAPI = hardcodedAPI(root, c.Path)
		}
	}
	return out
}

// composeFile is the compose file of the root, else the one a devcontainer points to.
func composeFile(containers []analysis.Container) string {
	for _, kind := range []string{"compose", "devcontainer"} {
		for _, c := range containers {
			if c.Kind == kind && (kind == "compose" || isComposeRef(c.File)) {
				return c.File
			}
		}
	}
	return ""
}

// isComposeRef reports whether a devcontainer entry points to a compose file and not to devcontainer.json.
func isComposeRef(file string) bool {
	return strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".yaml")
}

func isFrontend(c Component) bool {
	return FrontendFramework(c.Framework) || c.Language == "static"
}

// FrontendFramework reports whether the components of a framework run in the browser.
func FrontendFramework(name string) bool {
	return slices.Contains([]string{"vite", "react", "vue", "next", "create-react-app", "angular"}, name)
}

// publicPrefix is the prefix of the variables a frontend build exposes to the browser.
var apiVariableName = regexp.MustCompile(
	`(?m)^((?:VITE|REACT_APP|NEXT_PUBLIC|VUE_APP)_[A-Z0-9_]*(?:API|URL|BASE|HOST|ENDPOINT)[A-Z0-9_]*)\s*=`)

// apiVariable returns the variable of .env.example in the component directory that holds the API URL, or "".
func apiVariable(root, dir string) string {
	if m := apiVariableName.FindStringSubmatch(exampleText(filepath.Join(root, filepath.FromSlash(dir)))); m != nil {
		return m[1]
	}
	return ""
}

// exampleText returns the text of the example environment of dir, or "" (see analysis.EnvExample).
func exampleText(dir string) string {
	_, data, err := sandbox.ExampleFile(dir)
	if err != nil {
		return ""
	}
	return string(data)
}

// hardcodedOrigin matches an API origin written in the code: `const API_ROOT = 'https://host/api'`.
var hardcodedOrigin = regexp.MustCompile(
	"(?i)(?:api|base|backend|server|endpoint)[A-Za-z_]*\\s*[:=]\\s*['\"`](https?://[^'\"`/\\s]+)")

var frontendSource = []string{".js", ".jsx", ".mjs", ".ts", ".tsx", ".vue"}

// hardcodedAPI returns the first API origin written in the source of the frontend at dir, or "".
func hardcodedAPI(root, dir string) string {
	var found string
	base := filepath.Join(root, filepath.FromSlash(dir), "src")
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return filepath.SkipDir
		}
		if d.IsDir() || !slices.Contains(frontendSource, filepath.Ext(path)) {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		if m := hardcodedOrigin.FindSubmatch(data); m != nil {
			found = string(m[1])
		}
		return nil
	})
	return found
}

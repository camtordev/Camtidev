package cascade

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Report is the stack found in a project.
type Report struct {
	// Components are the buildable parts, web first.
	Components []Component
	// ComposeFile is the compose file of the project, relative to its root, or "".
	ComposeFile string
	// Databases are the database engines found, e.g. mysql.
	Databases []string
	// Mail is true when .env.example configures outgoing mail.
	Mail bool
	// ServiceHints are variables whose default points to a local service (P1-H01).
	ServiceHints []ServiceHint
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

var skipDirs = []string{".git", "node_modules", "vendor", "dist", "build", "target", ".next", ".camtidev",
	"__pycache__", "testdata"}

const maxDepth = 3

// Languages in order of priority when one directory has several manifests.
var languageRank = []string{"php", "java", "typescript", "javascript", "static"}

// Detect walks the project at root.
func Detect(root string) (Report, error) {
	var rep Report
	byDir := map[string]Component{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			tooDeep := strings.Count(rel, string(filepath.Separator)) >= maxDepth
			if path != root && (slices.Contains(skipDirs, d.Name()) || tooDeep) {
				return filepath.SkipDir
			}
			return nil
		}
		inspect(root, filepath.ToSlash(rel), &rep, byDir)
		return nil
	})
	for _, c := range byDir {
		rep.Components = append(rep.Components, c)
	}
	slices.SortFunc(rep.Components, compareComponents)
	slices.Sort(rep.Databases)
	rep.Databases = slices.Compact(rep.Databases)
	return rep, err
}

// compareComponents puts web frontends first, then the root, then by path.
func compareComponents(a, b Component) int {
	if fa, fb := isFrontend(a), isFrontend(b); fa != fb {
		if fa {
			return -1
		}
		return 1
	}
	return strings.Compare(a.Path, b.Path)
}

func isFrontend(c Component) bool {
	return slices.Contains([]string{"vite", "react", "vue", "next", "create-react-app", "angular"}, c.Framework) ||
		c.Language == "static"
}

func inspect(root, rel string, rep *Report, byDir map[string]Component) {
	dir, base := filepath.ToSlash(filepath.Dir(filepath.FromSlash(rel))), filepath.Base(rel)
	data := func() []byte { b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); return b }
	if !inspectManifest(root, dir, base, data, rep, byDir) {
		inspectConfig(rel, dir, base, data, rep)
	}
	if isSource(base) {
		rep.ServiceHints = append(rep.ServiceHints, serviceHints(data(), rel)...)
	}
}

// inspectManifest handles the files that declare a component; it reports whether base was one.
func inspectManifest(root, dir, base string, data func() []byte, rep *Report, byDir map[string]Component) bool {
	switch {
	case base == "composer.json":
		fw := ""
		if strings.Contains(string(data()), `"laravel/framework"`) {
			fw = "laravel"
		}
		add(byDir, Component{Path: dir, Language: "php", Framework: fw, Port: 8080})
	case base == "pom.xml" || base == "build.gradle" || base == "build.gradle.kts":
		content := string(data())
		fw := ""
		if strings.Contains(content, "spring-boot") {
			fw = "spring"
		}
		add(byDir, Component{Path: dir, Language: "java", Framework: fw, Port: springPort(root, dir)})
		rep.Databases = append(rep.Databases, dependencyDatabases(content, javaDatabases)...)
	case base == "package.json":
		if c, ok := nodeComponent(root, dir, data()); ok {
			add(byDir, c)
		}
		rep.Databases = append(rep.Databases, dependencyDatabases(string(data()), nodeDatabases)...)
	case base == "index.html" && (dir == "." || dir == "public"):
		add(byDir, Component{Path: ".", Language: "static", Port: 8080})
	default:
		return false
	}
	return true
}

// inspectConfig handles environment, container and framework configuration files.
func inspectConfig(rel, dir, base string, data func() []byte, rep *Report) {
	switch {
	case base == ".env.example":
		inspectEnv(data(), rep)
	case dir == "." && isComposeFile(base):
		rep.ComposeFile = base
	case rel == ".devcontainer/devcontainer.json":
		if f := devcontainerCompose(data()); f != "" && rep.ComposeFile == "" {
			rep.ComposeFile = filepath.ToSlash(filepath.Join(".devcontainer", f))
		}
	case base == "application.properties" || base == "application.yml":
		rep.Databases = append(rep.Databases, dependencyDatabases(string(data()), javaDatabases)...)
	}
}

// add keeps one component per directory, the one with the best ranked language.
func add(byDir map[string]Component, c Component) {
	rank := func(c Component) int { return slices.Index(languageRank, c.Language) }
	if prev, ok := byDir[c.Path]; ok && rank(prev) <= rank(c) {
		return
	}
	byDir[c.Path] = c
}

func isComposeFile(base string) bool {
	return slices.Contains([]string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"}, base)
}

func devcontainerCompose(data []byte) string {
	var dc struct {
		DockerComposeFile any `json:"dockerComposeFile"`
	}
	if json.Unmarshal(data, &dc) != nil {
		return ""
	}
	if s, ok := dc.DockerComposeFile.(string); ok {
		return s
	}
	return ""
}

var dbConnection = regexp.MustCompile(`(?m)^DB_CONNECTION=(\w+)`)

func inspectEnv(data []byte, rep *Report) {
	if m := dbConnection.FindSubmatch(data); m != nil {
		rep.Databases = append(rep.Databases, string(m[1]))
	}
	if regexp.MustCompile(`(?m)^(MAIL_HOST|MAIL_MAILER|SMTP_HOST|EMAIL_HOST)=`).Match(data) {
		rep.Mail = true
	}
}

var nodeFrameworks = []string{"next", "vite", "react-scripts", "@angular/core", "vue", "react", "express", "fastify"}

var nodeDatabases = map[string]string{`"pg"`: "postgresql", `"mysql2"`: "mysql", `"mysql"`: "mysql"}

var javaDatabases = map[string]string{"postgresql": "postgresql", "mysql-connector": "mysql",
	"mariadb-java-client": "mysql", "jdbc:mysql": "mysql"}

func nodeComponent(root, dir string, data []byte) (Component, bool) {
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return Component{}, false
	}
	c := Component{Path: dir, Language: "javascript", Port: 3000}
	if _, err := os.Stat(filepath.Join(root, dir, "tsconfig.json")); err == nil {
		c.Language = "typescript"
	}
	for _, fw := range nodeFrameworks {
		_, dep := pkg.Dependencies[fw]
		_, dev := pkg.DevDependencies[fw]
		if dep || dev {
			c.Framework = strings.TrimPrefix(strings.TrimSuffix(fw, "/core"), "@")
			if fw == "react-scripts" {
				c.Framework = "create-react-app"
			}
			break
		}
	}
	if isFrontend(c) {
		c.Port = 8080
		c.APIVar = apiVariable(root, dir)
		if c.APIVar == "" {
			c.HardcodedAPI = hardcodedAPI(root, dir)
		}
	}
	return c, true
}

// publicPrefix is the prefix of the variables a frontend build exposes to the browser.
var apiVariableName = regexp.MustCompile(
	`(?m)^((?:VITE|REACT_APP|NEXT_PUBLIC|VUE_APP)_[A-Z0-9_]*(?:API|URL|BASE|HOST|ENDPOINT)[A-Z0-9_]*)\s*=`)

// apiVariable returns the variable of .env.example in the component directory that holds the API URL, or "".
func apiVariable(root, dir string) string {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), ".env.example"))
	if err != nil {
		return ""
	}
	if m := apiVariableName.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}

func dependencyDatabases(content string, markers map[string]string) []string {
	var out []string
	for marker, engine := range markers {
		if strings.Contains(content, marker) {
			out = append(out, engine)
		}
	}
	return out
}

var serverPort = regexp.MustCompile(`(?m)^\s*server\.port\s*[=:]\s*(?:\$\{PORT:)?(\d{2,5})`)

// springPort reads server.port from application.properties, defaulting to 8080.
func springPort(root, dir string) int {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), "src", "main", "resources",
		"application.properties"))
	if err == nil {
		if m := serverPort.FindSubmatch(data); m != nil {
			if p, err := strconv.Atoi(string(m[1])); err == nil {
				return p
			}
		}
	}
	return 8080
}

func isSource(base string) bool {
	for _, ext := range []string{".js", ".mjs", ".ts", ".php", ".py", ".java"} {
		if strings.HasSuffix(base, ext) && !strings.HasSuffix(base, ".d.ts") {
			return true
		}
	}
	return false
}

// localDefault matches `process.env.X ?? "http://localhost:3030/..."` and similar fallbacks.
var localDefault = regexp.MustCompile(
	`(?:process\.env\.|env\(\s*['"]|getenv\(\s*['"]|environ\.get\(\s*['"])([A-Z][A-Z0-9_]*)['"]?\s*\)?\s*` +
		`(?:\?\?|\|\||,)\s*['"]((?:https?|redis|amqp)://(?:localhost|127\.0\.0\.1):\d+[^'"]*)['"]`)

func serviceHints(data []byte, rel string) []ServiceHint {
	var out []ServiceHint
	for _, m := range localDefault.FindAllSubmatch(data, -1) {
		out = append(out, ServiceHint{Variable: string(m[1]), Default: string(m[2]), File: rel})
	}
	return out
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

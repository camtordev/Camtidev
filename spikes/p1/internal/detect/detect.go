// Package detect finds the components, databases and container setup of a materialized project.
//
// Throwaway P1 code: rules are a minimal subset, not the product's adapters.
package detect

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Report is the detected stack.
type Report struct {
	Components   []Component   `json:"components"`
	Containers   []string      `json:"containers,omitempty"`
	Databases    []Evidence    `json:"databases,omitempty"`
	ServiceHints []ServiceHint `json:"serviceHints,omitempty"`
}

// Component is one buildable part of the project.
type Component struct {
	Path           string `json:"path"`
	Language       string `json:"language"`
	Framework      string `json:"framework"`
	PackageManager string `json:"packageManager"`
	Evidence       string `json:"evidence"`
	// DefaultPort is the port the code listens on when known.
	DefaultPort int `json:"defaultPort,omitempty"`
}

// Evidence ties a value to the file that shows it.
type Evidence struct {
	Value string `json:"value"`
	File  string `json:"file"`
}

// ServiceHint is an environment variable whose default points to a local service the project needs.
type ServiceHint struct {
	Variable string `json:"variable"`
	Default  string `json:"default"`
	Port     int    `json:"port"`
	File     string `json:"file"`
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "target": true,
	".next": true, "__pycache__": true,
}

const maxDepth = 3

// Detect walks the project directory and reports its stack.
func Detect(root string) (Report, error) {
	var rep Report
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if skipDirs[d.Name()] || strings.Count(rel, string(filepath.Separator)) >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		inspectFile(root, rel, &rep)
		return nil
	})
	sort.Slice(rep.Components, func(i, j int) bool { return rep.Components[i].Path < rep.Components[j].Path })
	return rep, err
}

func inspectFile(root, rel string, rep *Report) {
	dir := filepath.Dir(rel)
	switch base := filepath.Base(rel); {
	case base == "package.json":
		if c, ok := nodeComponent(root, rel); ok {
			rep.Components = append(rep.Components, c)
		}
		rep.Databases = append(rep.Databases, depsDatabases(root, rel, nodeDBs)...)
	case base == "composer.json":
		rep.Components = append(rep.Components, Component{Path: dir, Language: "php",
			Framework:      frameworkIn(root, rel, map[string]string{"laravel/framework": "laravel"}),
			PackageManager: "composer", Evidence: rel})
	case base == "pom.xml" || base == "build.gradle" || base == "build.gradle.kts":
		pm := map[bool]string{true: "maven", false: "gradle"}[base == "pom.xml"]
		rep.Components = append(rep.Components, Component{Path: dir, Language: "java",
			Framework:      frameworkIn(root, rel, map[string]string{"spring-boot": "spring"}),
			PackageManager: pm, Evidence: rel, DefaultPort: springPort(root, dir)})
		rep.Databases = append(rep.Databases, depsDatabases(root, rel, javaDBs)...)
	case isCompose(rel) || rel == filepath.Join(".devcontainer", "devcontainer.json"):
		rep.Containers = append(rep.Containers, rel)
	case base == ".env.example":
		rep.Databases = append(rep.Databases, envDatabases(root, rel)...)
	case isSource(base):
		rep.ServiceHints = append(rep.ServiceHints, serviceHints(root, rel)...)
	}
}

func isCompose(rel string) bool {
	switch rel {
	case "docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml":
		return true
	}
	return false
}

func isSource(base string) bool {
	for _, ext := range []string{".ts", ".js", ".mjs", ".php", ".py", ".java"} {
		if strings.HasSuffix(base, ext) && !strings.HasSuffix(base, ".d.ts") {
			return true
		}
	}
	return false
}

type packageJSON struct {
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

var nodeFrameworks = []struct{ dep, name string }{
	{"next", "next"}, {"@nestjs/core", "nest"}, {"vite", "vite"}, {"react-scripts", "create-react-app"},
	{"express", "express"}, {"fastify", "fastify"}, {"react", "react"}, {"vue", "vue"},
}

var nodeDBs = map[string]string{"pg": "postgresql", "mysql2": "mysql", "mysql": "mysql", "sqlite3": "sqlite",
	"better-sqlite3": "sqlite", "mongoose": "mongodb", "mongodb": "mongodb"}

var javaDBs = map[string]string{"postgresql": "postgresql", "mysql-connector": "mysql", "mariadb-java-client": "mariadb",
	"h2database": "h2"}

func nodeComponent(root, rel string) (Component, bool) {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return Component{}, false
	}
	var pkg packageJSON
	if json.Unmarshal(data, &pkg) != nil {
		return Component{}, false
	}
	dir := filepath.Dir(rel)
	c := Component{Path: dir, Language: "javascript", Framework: "unknown", PackageManager: "npm", Evidence: rel}
	if _, err := os.Stat(filepath.Join(root, dir, "tsconfig.json")); err == nil {
		c.Language = "typescript"
	}
	for _, lock := range []struct{ file, pm string }{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}} {
		if _, err := os.Stat(filepath.Join(root, dir, lock.file)); err == nil {
			c.PackageManager = lock.pm
		}
	}
	for _, fw := range nodeFrameworks {
		if _, ok := pkg.Dependencies[fw.dep]; ok {
			c.Framework = fw.name
			break
		}
		if _, ok := pkg.DevDependencies[fw.dep]; ok {
			c.Framework = fw.name
			break
		}
	}
	return c, true
}

func frameworkIn(root, rel string, markers map[string]string) string {
	data, _ := os.ReadFile(filepath.Join(root, rel))
	for marker, name := range markers {
		if strings.Contains(string(data), marker) {
			return name
		}
	}
	return "unknown"
}

func depsDatabases(root, rel string, markers map[string]string) []Evidence {
	data, _ := os.ReadFile(filepath.Join(root, rel))
	var out []Evidence
	for marker, engine := range markers {
		if strings.Contains(string(data), `"`+marker+`"`) || strings.Contains(string(data), marker+"<") ||
			strings.Contains(string(data), ">"+marker) {
			out = append(out, Evidence{Value: engine, File: rel})
		}
	}
	return out
}

var dbConnection = regexp.MustCompile(`(?m)^DB_CONNECTION=(\w+)`)

func envDatabases(root, rel string) []Evidence {
	data, _ := os.ReadFile(filepath.Join(root, rel))
	if m := dbConnection.FindSubmatch(data); m != nil {
		return []Evidence{{Value: string(m[1]), File: rel}}
	}
	return nil
}

// localDefault matches `process.env.X ?? "http://localhost:3030/..."` and similar fallbacks.
var localDefault = regexp.MustCompile(
	`(?:process\.env\.|env\(\s*['"]|getenv\(\s*['"]|environ\.get\(\s*['"])([A-Z][A-Z0-9_]*)['"]?\s*\)?\s*` +
		`(?:\?\?|\|\||,)\s*['"]((?:https?|postgres|mysql|redis|amqp)://(?:localhost|127\.0\.0\.1):(\d+)[^'"]*)['"]`)

var listenPort = regexp.MustCompile(`process\.env\.PORT\s*(?:\?\?|\|\|)\s*(\d{2,5})`)

func serviceHints(root, rel string) []ServiceHint {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return nil
	}
	var out []ServiceHint
	for _, m := range localDefault.FindAllSubmatch(data, -1) {
		out = append(out, ServiceHint{Variable: string(m[1]), Default: string(m[2]), Port: atoi(string(m[3])),
			File: rel})
	}
	return out
}

// ListenPort returns the default port a Node component listens on, or 0.
func ListenPort(root string, c Component) int {
	port := 0
	_ = filepath.WalkDir(filepath.Join(root, c.Path), func(path string, d fs.DirEntry, err error) error {
		if err != nil || port != 0 {
			return filepath.SkipDir
		}
		if d.IsDir() && skipDirs[d.Name()] {
			return filepath.SkipDir
		}
		if !d.IsDir() && isSource(d.Name()) {
			data, _ := os.ReadFile(path)
			if m := listenPort.FindSubmatch(data); m != nil {
				port = atoi(string(m[1]))
			}
		}
		return nil
	})
	return port
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

var serverPort = regexp.MustCompile(`(?m)^\s*server\.port\s*[=:]\s*(\d{2,5})\s*$`)

// springPort reads server.port from application.properties, defaulting to 8080.
func springPort(root, dir string) int {
	data, err := os.ReadFile(filepath.Join(root, dir, "src", "main", "resources", "application.properties"))
	if err == nil {
		if m := serverPort.FindSubmatch(data); m != nil {
			return atoi(string(m[1]))
		}
	}
	return 8080
}

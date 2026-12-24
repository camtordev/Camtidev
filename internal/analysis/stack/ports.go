package stack

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

var (
	// envPort matches `process.env.PORT ?? 3000`.
	envPort = regexp.MustCompile(`process\.env\.PORT\s*(?:\?\?|\|\|)\s*['"]?(\d{2,5})`)
	// readsPort matches a program that takes its port from the environment, under any name with PORT.
	readsPort = regexp.MustCompile(`(?:process\.env|environ(?:\.get)?|getenv)\W{1,4}\w*PORT\b|` +
		`\{[^}]*\bPORT\b[^}]*\}\s*=\s*process\.env`)
	// nodePort matches the port that a Node server has in its code, straight in listen() or in the variable that goes
	// there.
	nodePort = regexp.MustCompile(`\.listen\(\s*['"]?(\d{2,5})\b|\.set\(\s*['"]port['"]\s*,\s*['"]?(\d{2,5})\b|` +
		`(?:const|let|var|,)\s*(?i:port)\s*=\s*['"]?(\d{2,5})\b`)
	// pythonPort matches the port of app.run and uvicorn.run.
	pythonPort = regexp.MustCompile(`\brun\([^)]*\bport\s*=\s*['"]?(\d{2,5})\b`)
	// yamlPort matches the port of the server section of an application.yml.
	yamlPort = regexp.MustCompile(`(?m)^server:[ \t]*\r?\n(?:[ \t]+\S.*\r?\n|[ \t]*\r?\n)*?` +
		`[ \t]+port:[ \t]*(?:\$\{\w+:)?(\d{2,5})`)
	yamlDotPort = regexp.MustCompile(`(?m)^server\.port:[ \t]*(?:\$\{\w+:)?(\d{2,5})`)
)

// springYAML are the files of Spring that may have its port when application.properties does not.
var springYAML = []string{"src/main/resources/application.yml", "src/main/resources/application.yaml"}

// browserDirs are the folders with the code that runs in the browser.
var browserDirs = []string{"public", "static", "assets", "client", "frontend", "test", "tests"}

// assignPorts gives each server the port of its code: the one that it uses when PORT is not set (RP-21), or the only
// one when it reads no variable.
func assignPorts(s *scan, comps []analysis.Component) {
	for i, c := range comps {
		if c.Kind != analysis.KindBackend {
			continue
		}
		found := 0
		switch c.Language {
		case "javascript", "typescript":
			found = cmp.Or(s.codePort(c.Path, envPort, false), s.literalPort(c.Path, nodePort))
		case "python":
			found = s.literalPort(c.Path, pythonPort)
		case "java":
			found = s.springPort(c)
		}
		comps[i].Port = cmp.Or(found, c.Port)
	}
}

// literalPort returns the port that re finds in the code at dir, or 0 when a file reads it from the environment.
func (s *scan) literalPort(dir string, re *regexp.Regexp) int {
	if slices.ContainsFunc(s.files, func(rel string) bool {
		return isSource(rel) && inside(dir, rel) && !inBrowser(dir, rel) && readsPort.MatchString(s.code(rel))
	}) {
		return 0
	}
	return s.codePort(dir, re, true)
}

// codePort returns the first port that re finds in the sources at dir, or 0; with server, the files nearest to dir come
// first and those of the browser do not count.
func (s *scan) codePort(dir string, re *regexp.Regexp, server bool) int {
	files := s.files
	if server {
		files = slices.Clone(files)
		slices.SortStableFunc(files, func(a, b string) int { return depth(a) - depth(b) })
	}
	for _, rel := range files {
		if !isSource(rel) || !inside(dir, rel) || server && inBrowser(dir, rel) {
			continue
		}
		if p := portIn(re, s.code(rel)); p != 0 {
			return p
		}
	}
	return 0
}

func inBrowser(dir, rel string) bool {
	return slices.ContainsFunc(strings.Split(strings.TrimPrefix(folder(rel), dir+"/"), "/"), func(name string) bool {
		return slices.Contains(browserDirs, name)
	})
}

// portIn returns the port of the first group of re that matched in text, or 0.
func portIn(re *regexp.Regexp, text string) int {
	groups := re.FindStringSubmatch(text)
	for _, group := range groups[min(len(groups), 1):] {
		if p, err := strconv.Atoi(group); err == nil {
			return p
		}
	}
	return 0
}

// springPort returns the port of application.yml, when the project has no application.properties with one.
func (s *scan) springPort(c analysis.Component) int {
	if c.Framework != "spring" || strings.Contains(s.code(join(c.Path, springProperties)), "server.port") {
		return 0
	}
	for _, name := range springYAML {
		text := s.code(join(c.Path, name))
		if p := cmp.Or(portIn(yamlPort, text), portIn(yamlDotPort, text)); p != 0 {
			return p
		}
	}
	return 0
}

const springProperties = "src/main/resources/application.properties"

func inside(dir, rel string) bool {
	return dir == "." || strings.HasPrefix(rel, dir+"/")
}

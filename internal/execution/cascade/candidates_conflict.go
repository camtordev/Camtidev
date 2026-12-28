package cascade

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

var (
	// libraryModule matches a frame of a trace of Python in an installed library, with its folder.
	libraryModule = regexp.MustCompile(`File "\S*/site-packages/(\w+)(?:/|\.py)`)
	// refusedImport matches a name that one library does not find in another: their versions do not go together.
	refusedImport = regexp.MustCompile(`(?:ImportError: cannot import name|AttributeError: module) '[^']+'`)
	// requirementName matches the name of a requirement at the start of its line.
	requirementName = regexp.MustCompile(`(?m)^\s*([A-Za-z0-9][\w.-]*)`)
)

// conflictCandidates proposes to update the library that does not find a name in another one, when the project fixes
// versions that do not go together. The trace says which library it is, so any pair is covered without knowing them.
func conflictCandidates(_ recipe.Recipe, f *sandbox.Failure, c recipe.Component, dir string) []Candidate {
	if c.Language != "python" || dir == "" {
		return nil
	}
	at := refusedImport.FindStringIndex(f.Log)
	if at == nil {
		return nil
	}
	frames := libraryModule.FindAllStringSubmatch(f.Log[:at[0]], -1)
	if len(frames) == 0 {
		return nil
	}
	name := requirementOf(readFile(dir, requirementsFile), frames[len(frames)-1][1])
	if name == "" {
		return nil
	}
	command := c.BuildEnv[railpackInstallCmd]
	if command == "" {
		if pythonManifest(dir) != requirementsFile {
			return nil
		}
		command = newVenv + " && " + venvBin + "/pip install -r " + requirementsFile
	}
	return []Candidate{{ID: "update:" + name,
		Why: "the version of " + name + " that the project fixes does not work with the others; update it",
		Operations: []RepairOp{{Op: opSetBuildVariable, Component: c.Name, Name: railpackInstallCmd,
			Value: command + " && " + venvBin + "/pip install --upgrade " + name}}}}
}

// requirementOf returns the requirement of a list whose package has the folder module: "Flask-Login" for flask_login.
func requirementOf(list, module string) string {
	plain := func(s string) string { return strings.ToLower(strings.NewReplacer("-", "_", ".", "_").Replace(s)) }
	for _, m := range requirementName.FindAllStringSubmatch(filepath.ToSlash(list), -1) {
		if plain(m[1]) == plain(module) {
			return m[1]
		}
	}
	return ""
}

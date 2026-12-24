package cascade

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// nodeTools are the programs that authors install in their own computer and use in the scripts, with the packages that
// bring them.
var nodeTools = map[string][]string{
	"nodemon": {"nodemon"}, "supervisor": {"supervisor"}, "node-dev": {"node-dev"}, "forever": {"forever"},
	"pm2": {"pm2"}, "pm2-runtime": {"pm2"}, "cross-env": {"cross-env"}, "env-cmd": {"env-cmd"},
	"ts-node": {"ts-node", "typescript"}, "ts-node-dev": {"ts-node-dev", "typescript"}, "tsc": {"typescript"},
	"babel-node": {"@babel/node", "@babel/core"}, "concurrently": {"concurrently"}, "rimraf": {"rimraf"},
	"npm-run-all": {"npm-run-all"}, "run-p": {"npm-run-all"}, "run-s": {"npm-run-all"},
	"webpack": {"webpack", "webpack-cli"}, "gulp": {"gulp"}, "grunt": {"grunt"}, "sequelize": {"sequelize-cli"},
	"knex": {"knex"}, "node-sass": {"node-sass"}, "sass": {"sass"}, "tsx": {"tsx"},
}

// watchers run a file and start it again when it changes; daemons leave it in the background and finish, which stops
// the container.
var (
	watchers = []string{"nodemon", "supervisor", "node-dev"}
	daemons  = []string{"forever", "pm2"}
	// mainFiles are the names of the main file of a server, in the order in which they are looked for.
	mainFiles = []string{"index.js", "server.js", "app.js", "bin/www", "src/index.js", "src/server.js", "src/app.js",
		"main.js"}
)

var (
	scriptSeparator = regexp.MustCompile(`&&|\|\||[;|&]`)
	assignment      = regexp.MustCompile(`^[A-Za-z_]\w*=\S*$`)
	runScript       = regexp.MustCompile(`\b(?:npm|yarn)\s+run(?:-script)?\s+([\w:.-]+)`)
	vueOutput       = regexp.MustCompile(`outputDir\s*:\s*(?:['"]([^'"]*)['"])?`)
	// plainCommand matches a command that needs no quotes, which would not survive the build.
	plainCommand = regexp.MustCompile(`^[\w./:=@ -]+$`)
)

// startNode completes how the component of dir starts, and returns the packages of the tools that its scripts use and
// nobody installs.
func startNode(c *recipe.Component, dir string, pkg nodePackage) []string {
	missing := missingTools(pkg, "build", nil)
	if isFrontend(Component{Framework: c.Framework, Language: c.Language}) {
		serveVue(c, dir, pkg)
		return missing
	}
	command, changed := nodeCommand(dir, pkg)
	if changed {
		setVar(&c.BuildEnv, railpackStartCmd, command)
		return missing
	}
	return missingTools(pkg, "start", missing)
}

// nodeCommand returns the command that starts the server of dir and whether it is not the one that Railpack finds: the
// file itself when the program that runs it is not installed or does not stay in the foreground, and the main file of
// a package that does not say how to start.
func nodeCommand(dir string, pkg nodePackage) (string, bool) {
	script := pkg.Scripts["start"]
	if script == "" {
		return mainCommand(dir, pkg.Main)
	}
	words := strings.Fields(script)
	var command []string
	for len(words) > 0 && (assignment.MatchString(words[0]) || words[0] == "cross-env") {
		if words[0] != "cross-env" {
			command = append(command, words[0])
		}
		words = words[1:]
	}
	if len(words) == 0 || !plainCommand.MatchString(script) {
		return "", false
	}
	file, ok := watchedFile(pkg, words[0], words[1:])
	if !ok {
		return "", false
	}
	return strings.Join(append(command, "node", file), " "), true
}

// mainCommand returns the command that starts the first of mainFiles, when the main file of the package is not there.
func mainCommand(dir, main string) (string, bool) {
	if main != "" && (fileExists(filepath.Join(dir, main)) || fileExists(filepath.Join(dir, main+".js"))) {
		return "", false
	}
	i := slices.IndexFunc(mainFiles, func(f string) bool {
		return fileExists(filepath.Join(dir, filepath.FromSlash(f)))
	})
	if i < 0 {
		return "", false
	}
	return "node " + mainFiles[i], true
}

// watchedFile returns the file that a watcher that is not installed, or a daemon, runs; without options that would
// change how it runs.
func watchedFile(pkg nodePackage, tool string, args []string) (string, bool) {
	switch {
	case slices.Contains(watchers, tool) && !pkg.has(tool):
	case slices.Contains(daemons, tool) && len(args) > 1 && args[0] == "start":
		args = args[1:]
	default:
		return "", false
	}
	switch {
	case len(args) == 0:
		return ".", true
	case len(args) == 1 && !strings.HasPrefix(args[0], "-") && !strings.HasSuffix(args[0], ".ts"):
		return args[0], true
	}
	return "", false
}

// missingTools adds to found the packages of the tools of a script, and of the scripts that it runs, that the package
// does not name.
func missingTools(pkg nodePackage, script string, found []string) []string {
	seen := map[string]bool{}
	pending := []string{script}
	for len(pending) > 0 {
		script, pending = pending[0], pending[1:]
		if seen[script] {
			continue
		}
		seen[script] = true
		text := pkg.Scripts[script]
		for _, m := range runScript.FindAllStringSubmatch(text, -1) {
			pending = append(pending, m[1])
		}
		for _, part := range scriptSeparator.Split(text, -1) {
			for _, tool := range programs(part) {
				if packages := nodeTools[tool]; len(packages) > 0 && !pkg.has(packages[0]) && !pkg.hasProgram(tool) &&
					!slices.Contains(found, packages[0]) {
					found = append(found, packages...)
				}
			}
		}
	}
	return found
}

// hasProgram reports whether a package of another name brings the program.
func (p nodePackage) hasProgram(tool string) bool {
	return p.has(tool) || (tool == "babel-node" && p.has("babel-cli")) || (tool == "gulp" && p.has("gulp-cli")) ||
		(tool == "grunt" && p.has("grunt-cli"))
}

// programs returns the programs that a simple command runs: its own and, after cross-env, the one that it starts.
func programs(command string) []string {
	var out []string
	for _, word := range strings.Fields(command) {
		if assignment.MatchString(word) {
			continue
		}
		out = append(out, word)
		if word != "cross-env" {
			break
		}
	}
	return out
}

// serveVue serves the files that Vue CLI compiles: Railpack does not know that tool, whose server is only for
// development.
func serveVue(c *recipe.Component, dir string, pkg nodePackage) {
	if !pkg.has("@vue/cli-service") || pkg.Scripts["build"] == "" || pkg.Scripts["start"] != "" &&
		!strings.Contains(pkg.Scripts["start"], "vue-cli-service") && !strings.Contains(pkg.Scripts["start"], "serve") {
		return
	}
	folder := "dist"
	if m := vueOutput.FindStringSubmatch(readFile(dir, "vue.config.js")); m != nil {
		folder = m[1]
	}
	if folder = filepath.ToSlash(filepath.Clean(folder)); filepath.IsLocal(folder) && folder != "." &&
		safePath.MatchString(folder) {
		setVar(&c.BuildEnv, railpackSPA, folder)
	}
}

package cascade

import (
	"cmp"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// railpackStartCmd replaces the start command of the image.
const railpackStartCmd = "RAILPACK_START_CMD"

// railpackMain are the files that Railpack runs when nothing says how to start, in its order.
var railpackMain = []string{"main.py", "app.py", "start.py", "bot.py", "hello.py", "server.py"}

var (
	webLine = regexp.MustCompile(`(?m)^web\s*:\s*(\S.*)$`)
	// webServer matches the servers that a project installs as one more package.
	webServer = regexp.MustCompile(`\b(gunicorn|uvicorn|uwsgi|waitress|daphne|hypercorn)\b`)
	// servedModule matches the application in the command of a web server: "gunicorn -w 4 shop.wsgi:app".
	servedModule = regexp.MustCompile(`\s([A-Za-z_][\w.]*:[A-Za-z_]\w*)\b`)
	flaskEnvApp  = regexp.MustCompile(`(?m)^\s*(?:export\s+)?FLASK_APP\s*=\s*['"]?([^'"\s#]+)`)
)

// configurePython completes the Python components: the packages of the ones without a manifest and the start command of
// the ones that Railpack does not know how to start. It returns the modules that nobody installs (installFromCode).
func configurePython(rc *recipe.Recipe, in Input) (unknown []string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if c.Language != "python" {
			continue
		}
		unknown = append(unknown, installFromCode(c, in.Target.SrcDir, in.CommitDate)...)
		dir := filepath.Join(in.Target.SrcDir, filepath.FromSlash(c.Path))
		requirePython(c, dir)
		addPythonLibraries(c, installedText(dir)+c.BuildEnv[railpackInstallCmd])
		if fileExists(filepath.Join(dir, "railpack.json")) {
			continue
		}
		fixGunicornFolder(c, dir)
		if in.Target.Config[settingsModule] != "" {
			delete(c.Env, settingsModule) // the dev says it
		}
		switch c.Framework {
		case "django":
			startDjango(c, dir)
			collectStatic(c, dir)
			linkFolders(c, dir)
		case "flask":
			if in.Target.Config["FLASK_APP"] == "" {
				startFlask(c, dir)
			}
		}
	}
	return unknown
}

// startDjango starts with the development server of Django the projects that install no other one, for which Railpack
// runs a gunicorn that is not there, and the ones whose manage.py is not in the root, for which it has no command.
func startDjango(c *recipe.Component, dir string) {
	code := pysource.Read(dir)
	folder := code.ManageDir()
	if folder == "" || !safePath.MatchString(folder) {
		return
	}
	manifests := installedText(dir)
	if web := procfileWeb(dir); web != "" && hasServerOf(web, manifests) {
		return
	}
	if folder == "." && strings.Contains(manifests, "gunicorn") {
		return
	}
	command := "python manage.py migrate --noinput --run-syncdb && python manage.py runserver 0.0.0.0:$PORT --noreload"
	if code.ServesStatic() {
		command += " --insecure" // without it, a project with DEBUG off has no styles
	}
	if folder != "." {
		command = "cd " + folder + " && " + command
	}
	setVar(&c.BuildEnv, railpackStartCmd, command)
}

// safePath matches the folders that a command names without quotes, which Railpack drops.
var safePath = regexp.MustCompile(`^[\w./-]+$`)

// startFlask starts with the command of Flask the projects that say no other one that works.
func startFlask(c *recipe.Component, dir string) {
	code := pysource.Read(dir)
	manifests := installedText(dir)
	web := procfileWeb(dir)
	if web != "" && hasServerOf(web, manifests) {
		return
	}
	app := ""
	if m := flaskEnvApp.FindStringSubmatch(readFile(dir, ".flaskenv")); m != nil {
		app = m[1]
	} else if m := servedModule.FindStringSubmatch(web); m != nil {
		app = m[1]
	}
	if app == "" && web == "" && startsAlone(code, dir, manifests) {
		return
	}
	if app == "" {
		app = code.FlaskApp()
	}
	if app == "" {
		return
	}
	command := "python -m flask run --host 0.0.0.0 --port $PORT"
	if tables := tablesCommand(code, dir); tables != "" { // some projects fail in every page without them (bluelog)
		command = "python -m flask " + tables + "; " + command
	}
	setVar(&c.BuildEnv, railpackStartCmd, command)
	setVar(&c.Env, "FLASK_APP", app)
}

// tablesCommand returns the command of Flask that creates the tables: the migrations, which do nothing the second time,
// or the one that the project wrote for it.
func tablesCommand(code *pysource.Source, dir string) string {
	if found, _ := filepath.Glob(filepath.Join(dir, "migrations", "versions", "*.py")); len(found) > 0 {
		return "db upgrade"
	}
	return code.CreateTablesCommand()
}

// startsAlone reports whether the command that Railpack chooses opens a server for the other containers: gunicorn, when
// it is installed, or the main file if it says its address.
func startsAlone(code *pysource.Source, dir, manifests string) bool {
	i := slices.IndexFunc(railpackMain, func(name string) bool { return fileExists(filepath.Join(dir, name)) })
	if i < 0 {
		return false
	}
	if strings.Contains(manifests, "gunicorn") {
		return code.DefinesApp(railpackMain[i])
	}
	return code.Listens(railpackMain[i])
}

// procfileWeb returns the command of the web process of the Procfile, or "".
func procfileWeb(dir string) string {
	if m := webLine.FindStringSubmatch(readFile(dir, "Procfile")); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// hasServerOf reports whether the web server that the command uses, if any, is among the installed packages.
func hasServerOf(command, manifests string) bool {
	m := webServer.FindStringSubmatch(command)
	return m == nil || strings.Contains(manifests, m[1])
}

// installedText returns the manifest of the packages, with the files that it includes, in lower case and without
// comments.
func installedText(dir string) string {
	name := cmp.Or(pythonManifest(dir), otherRequirements(dir))
	if name == "" {
		return ""
	}
	var b strings.Builder
	seen := map[string]bool{}
	pending := []string{name}
	for len(pending) > 0 {
		name, pending = pending[0], pending[1:]
		if seen[name] || !filepath.IsLocal(filepath.FromSlash(name)) {
			continue
		}
		seen[name] = true
		text := readFile(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, ".toml") {
			text = optionalTables.ReplaceAllString(text, "")
		}
		for line := range strings.Lines(text) {
			line, _, _ = strings.Cut(line, "#")
			b.WriteString(strings.ToLower(strings.TrimSpace(line)) + "\n")
		}
		for _, m := range includedFile.FindAllStringSubmatch(text, -1) {
			pending = append(pending, path.Join(path.Dir(name), m[1]))
		}
	}
	return b.String()
}

// optionalTables matches the tables of a pyproject.toml with packages that are only installed when somebody asks for
// their group: incubator has gunicorn in the one of its production.
var optionalTables = regexp.MustCompile(`(?m)^\[(?:dependency-groups|project\.optional-dependencies|` +
	`tool\.poetry\.(?:group\.|dev-)[^\]\n]*|tool\.pdm\.dev-dependencies|tool\.uv[^\]\n]*)\]` +
	`[^\n]*\n(?:[^\[\n][^\n]*\n?|\n)*`)

// includedFile matches the file that a requirements file includes.
var includedFile = regexp.MustCompile(`(?m)^\s*(?:-r|--requirement)[ =]\s*(\S+)`)

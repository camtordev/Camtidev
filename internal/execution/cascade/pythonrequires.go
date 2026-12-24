package cascade

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// requiredPythons are the versions of Python for a project that says which ones it accepts, in the order in which they
// are tried after the one of Railpack: the nearest older ones and then the newer ones.
var requiredPythons = []version{{3, 13}, {3, 12}, {3, 11}, {3, 10}, {3, 9}, {3, 14}, {3, 15}}

// requiresPython matches the versions of Python that a pyproject.toml accepts, in the standard table or in Poetry's.
var requiresPython = regexp.MustCompile(`(?m)^\s*(?:requires-python|python)\s*=\s*["']([^"']+)["']`)

// requirePython changes the version of Python of the build when the pyproject.toml of dir does not accept it. The tools
// that read that file stop with another one.
func requirePython(c *recipe.Component, dir string) {
	m := requiresPython.FindStringSubmatch(readFile(dir, "pyproject.toml"))
	if m == nil || choosesPython(dir) {
		return
	}
	accepted := strings.ReplaceAll(m[1], "~=", "~")
	name := runtimeVars["python"]
	if n := minorVersion.FindStringSubmatch(c.BuildEnv[name]); n != nil &&
		(version{number(n[1]), number(n[2])}).satisfies(accepted) {
		return
	}
	for i, v := range requiredPythons {
		if v.satisfies(accepted) {
			if i > 0 || c.BuildEnv[name] != "" {
				setVar(&c.BuildEnv, name, v.String())
			}
			return
		}
	}
}

// appFolder is the folder of the application in the images of Railpack.
const appFolder = "/app"

var (
	configuredFolder = regexp.MustCompile(`(?m)^\s*chdir\s*=\s*['"](/[^'"]*)['"]`)
	commandFolder    = regexp.MustCompile(`--chdir[ =](/\S*)`)
)

// fixGunicornFolder makes gunicorn start when its command or its configuration names a folder of the image of the
// author. The configuration is read before any option can change it, so that folder becomes a link to the one here.
func fixGunicornFolder(c *recipe.Component, dir string) {
	web := procfileWeb(dir)
	if m := commandFolder.FindStringSubmatch(web); m != nil && !inApp(m[1]) {
		web = strings.Replace(web, m[1], folderHere(dir, m[1]), 1)
		setVar(&c.BuildEnv, railpackStartCmd, web)
	}
	m := configuredFolder.FindStringSubmatch(readFile(dir, "gunicorn.conf.py"))
	if m == nil || inApp(m[1]) || !safePath.MatchString(m[1]) {
		return
	}
	if web == "" || !strings.Contains(web, "gunicorn") {
		app := pysource.Read(dir).WSGIApplication()
		if app == "" || !fileExists(filepath.Join(dir, "manage.py")) {
			return
		}
		web = "python manage.py migrate --noinput && gunicorn --bind 0.0.0.0:$PORT " + app
	}
	if s := manageSettings.FindStringSubmatch(readFile(dir, "manage.py")); s != nil {
		setVar(&c.Env, settingsModule, s[1]) // the environment of the author also said it to gunicorn
	}
	folder := path.Clean(m[1])
	setVar(&c.BuildEnv, railpackStartCmd,
		"mkdir -p "+path.Dir(folder)+" && ln -sfn "+folderHere(dir, folder)+" "+folder+" && "+web)
}

// settingsModule is the variable with the settings of Django, and manageSettings matches the ones that manage.py uses.
const settingsModule = "DJANGO_SETTINGS_MODULE"

var manageSettings = regexp.MustCompile(`DJANGO_SETTINGS_MODULE['"]\s*,\s*['"]([\w.]+)['"]`)

func inApp(folder string) bool {
	return folder == appFolder || strings.HasPrefix(folder, appFolder+"/")
}

// folderHere returns where a folder of the image of the author is in the one of Railpack: the longest end of its path
// that the project has, or the folder of the application.
func folderHere(dir, folder string) string {
	parts := strings.Split(strings.Trim(path.Clean(folder), "/"), "/")
	for i := 1; i < len(parts); i++ {
		rest := strings.Join(parts[i:], "/")
		if found, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(rest), "*")); len(found) > 0 &&
			safePath.MatchString(rest) {
			return appFolder + "/" + rest
		}
	}
	return appFolder
}

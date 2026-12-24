package cascade

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/execution/cascade/pysource"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	// newVenv creates the virtual environment where Railpack puts it.
	newVenv = "python -m venv /app/.venv"
	// ownPython copies the Python of the build inside the application and creates the environment with it. Railpack
	// does not see a project of Python without manifests: it would leave the interpreter out of the image.
	ownPython = "cp -rL $(mise where python) /app/.python && /app/.python/bin/python3 -m venv /app/.venv"
)

// installFromCode gives the build of a Python component without the usual manifests its packages: the ones of a
// requirements file with another name, or the ones that its code imports. They are of the time of the last commit or of
// the version of Django that created the project, whichever is first. It returns the modules that no known package
// gives. They are not installed: anybody can register a package with the name of a module, and its code would run here.
func installFromCode(c *recipe.Component, src string, commit time.Time) []string {
	dir := filepath.Join(src, filepath.FromSlash(c.Path))
	if pythonManifest(dir) != "" {
		return nil
	}
	date, args, guessed := commit, "-r "+otherRequirements(dir), []string(nil)
	if otherRequirements(dir) == "" {
		var known []string
		known, guessed, date = packagesOfCode(dir, commit)
		if len(known) == 0 {
			return guessed
		}
		args = strings.Join(known, " ")
	}
	install := pipInstall(date)
	command := ownPython + install.prepare + " && " + install.command + " " + args
	if strings.Contains(args, "mysqlclient") {
		_ = addPackage(c, "default-libmysqlclient-dev")
		_ = addPackage(c, "pkg-config")
	}
	addLibraries(c, installedText(dir)+args)
	setVar(&c.BuildEnv, railpackPackages, "python@"+pythonOf(date))
	setInstall(c, command)
	setVar(&c.Env, "PYTHONUNBUFFERED", "1")
	return guessed
}

// packagesOfCode reads the packages from the code at dir, and the date of the versions to install.
func packagesOfCode(dir string, commit time.Time) (known, guessed []string, date time.Time) {
	code := pysource.Read(dir)
	packages := code.Packages()
	series, until := code.DjangoSeries()
	for i, name := range packages.Known {
		if name == "django" && series != "" {
			packages.Known[i] = "Django==" + series + ".*"
		}
	}
	if !until.IsZero() && (commit.IsZero() || until.Before(commit)) {
		commit = until
	}
	return packages.Known, packages.Guessed, commit
}

// otherRequirements returns the requirements file of dir when it has another name, or "".
func otherRequirements(dir string) string {
	for _, pattern := range []string{"requirements/prod*.txt", "requirements/base.txt", "requirements/common.txt",
		"requirements/*.txt", "requirement*.txt", "req*.txt"} {
		found, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
		for _, p := range found {
			if rel, err := filepath.Rel(dir, p); err == nil && safePath.MatchString(filepath.ToSlash(rel)) {
				return filepath.ToSlash(rel)
			}
		}
	}
	return ""
}

// setInstall replaces the installation of the packages of c.
func setInstall(c *recipe.Component, command string) {
	setVar(&c.BuildEnv, railpackInstallCmd, command)
	// Railpack adds the folder to the path only with its own installation, and the start command needs it.
	setVar(&c.Env, "PATH", venvBin+":"+imagePath)
}

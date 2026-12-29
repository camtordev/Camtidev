package cascade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// pythonReleases are the versions of Python that the build can install already compiled, the oldest first. Python 3.8
// is not here: the origin of its compiled files could not be verified, and that check is never turned off.
var pythonReleases = []struct{ version, released string }{
	{"3.9", "2020-10-05"}, {"3.10", "2021-10-04"}, {"3.11", "2022-10-24"}, {"3.12", "2023-10-02"},
	{"3.13", "2024-10-07"},
}

// pythonOf returns the version of Python of the projects of a date: the last one that had been out for a year, the time
// that the packages take to have compiled files for it. Without a date it is the newest.
func pythonOf(date time.Time) string {
	last := pythonReleases[len(pythonReleases)-1].version
	if date.IsZero() {
		return last
	}
	version := pythonReleases[0].version
	for _, r := range pythonReleases {
		released, err := time.Parse(time.DateOnly, r.released)
		if err == nil && !released.AddDate(1, 0, 0).After(date) {
			version = r.version
		}
	}
	return version
}

// installer is how the packages are installed in the virtual environment.
type installer struct{ prepare, command string }

// oldestLimit is the first day when the packages had compiled files for the oldest Python: a project from before gets
// the versions of that day, which still come before the next major ones of its time.
const oldestLimit = "2021-01-15"

// pipInstall returns the installer that only sees the packages that had come out at date, also the ones that build the
// others; without a date it is the pip of the environment. The compiler of the image stops at old code of C, and
// -fpermissive makes it only warn.
func pipInstall(date time.Time) installer {
	pip := venvBin + "/pip install"
	if date.IsZero() {
		return installer{command: pip}
	}
	limit := max(date.UTC().AddDate(0, 0, 1).Format(time.DateOnly), oldestLimit)
	uv := "env CFLAGS=-fpermissive " + venvBin + "/uv pip install --python " + venvBin + "/python"
	return installer{prepare: " && " + pip + " uv", command: uv + " --exclude-newer " + limit}
}

// era is the single retry of a run with the packages of the time of the project.
type era struct {
	used bool
	// before and failure are the recipe that started worst and why, while the retry can still be undone.
	before  *recipe.Recipe
	failure *sandbox.Failure
	// needed are the extensions of PHP that each component asks for, while the usual ones are added to them.
	needed map[string]string
	// published has the components whose version of Python was already looked for among the published packages.
	published map[string]bool
	// lists has, for each time that the list of packages of a component was written again, the ones that had failed.
	lists map[string][][]string
}

// missingSetting matches the failures that ask for a variable, which no version of a package repairs.
var missingSetting = regexp.MustCompile(`(?i:environment variable)|KeyError: '[A-Z][A-Z0-9_]+'|UndefinedValueError`)

// useEra installs, once, the packages of a Python component that failed as they were on the day of the last commit,
// with a Python of that time. A requirements file rarely fixes every version, and the ones of today break the code of
// years ago (job-web-demo) or do not build with the Python of today (sayhello).
func (c Cascade) useEra(ctx context.Context, in Input, rc *recipe.Recipe, f *sandbox.Failure, e *era) bool {
	if e.used || in.CommitDate.IsZero() || missingSetting.MatchString(f.Log) {
		return false
	}
	before := rc.Clone()
	for i := range rc.Components {
		x := &rc.Components[i]
		_, other := rc.Component(f.Component)
		if x.Language != "python" || (other && x.Name != f.Component) || answered(*rc, x.Name) {
			continue
		}
		if installEra(x, filepath.Join(in.Target.SrcDir, filepath.FromSlash(x.Path)), in.CommitDate) {
			c.logger().InfoContext(ctx, "trying the packages of the time of the project", "component", x.Name,
				"date", in.CommitDate.Format(time.DateOnly))
			e.used = true
		}
	}
	if e.used {
		e.before, e.failure = &before, f
	}
	return e.used
}

// adjustAll corrects by itself what adjust does and, in a Python component, a package that is not there and then the
// versions of all of them.
func (c Cascade) adjustAll(ctx context.Context, in Input, rc *recipe.Recipe, f *sandbox.Failure, e *era) bool {
	if c.adjust(ctx, rc, f) {
		return true
	}
	var wrong *sandbox.WrongPort
	if errors.As(f, &wrong) {
		return false // it runs
	}
	src := in.Target.SrcDir
	return c.loadTables(ctx, in, rc, f) || c.allowEarlyReads(ctx, rc, f) || c.addMissing(ctx, src, rc, f) ||
		c.addMissingLibrary(ctx, rc, f) || c.adjustNode(ctx, src, rc, f) || c.withoutDevGem(ctx, src, rc, f) ||
		c.adjustRuby(ctx, rc, f) || c.useFlaskModule(ctx, src, rc, f) ||
		c.usePublishedPython(ctx, src, rc, f, e) || c.writePublishedList(ctx, src, rc, f, e) ||
		c.useEra(ctx, in, rc, f, e) || c.useOlderPython(ctx, src, rc, f)
}

// tooNew matches a version that the project fixes and that came out, or was published again, after the limit of
// pipInstall, with the day when it did.
var tooNew = regexp.MustCompile("`([A-Za-z0-9._-]+)` was filtered by `exclude-newer`[^\n]*" +
	`published at (\d{4}-\d{2}-\d{2})T`)

// dateLimit matches the limit in the command of pipInstall.
var dateLimit = regexp.MustCompile(`--exclude-newer \d{4}-\d{2}-\d{2}`)

// allowNewer lets the installation see the later day of a package that the project fixes to a version of after the
// limit (atomicwrites 1.3.0 was published again in 2022). Each package counts once.
func (c Cascade) allowNewer(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || f.Stage != sandbox.StageBuild {
		return false
	}
	x := &rc.Components[i]
	command := x.BuildEnv[railpackInstallCmd]
	limit := dateLimit.FindString(command)
	changed := false
	for _, m := range tooNew.FindAllStringSubmatch(f.Log, -1) {
		option := " --exclude-newer-package " + m[1] + "="
		day, err := time.Parse(time.DateOnly, m[2])
		if err != nil || limit == "" || strings.Contains(command, option) {
			continue
		}
		// After every use of the limit: the packages that addMissing adds read it too.
		command = strings.ReplaceAll(command, limit, limit+option+day.AddDate(0, 0, 1).Format(time.DateOnly))
		c.logger().InfoContext(ctx, "a fixed version is newer than the project", "component", x.Name, "package", m[1])
		changed = true
	}
	if changed {
		setInstall(x, command)
	}
	return changed
}

// oldMetadata matches a package that uv refuses because of how it writes its own requirements, as "pytz>dev" in
// celery 4.3; the pip of an old Python takes it.
var oldMetadata = regexp.MustCompile(`has invalid metadata|Metadata for .* could not be parsed`)

// uvInstall matches the command of pipInstall with a limit.
var uvInstall = regexp.MustCompile(venvBin + `/uv pip install --python \S+(?: --exclude-newer(?:-package)? \S+)+`)

// plainPip installs with pip, without the limit of the date, the packages that uv refuses.
func (c Cascade) plainPip(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || f.Stage != sandbox.StageBuild || !oldMetadata.MatchString(f.Log) {
		return false
	}
	x := &rc.Components[i]
	command := x.BuildEnv[railpackInstallCmd]
	if !uvInstall.MatchString(command) {
		return false
	}
	c.logger().InfoContext(ctx, "a package has metadata that only pip reads", "component", x.Name)
	setInstall(x, uvInstall.ReplaceAllString(command, venvBin+"/pip install"+buildApart))
	return true
}

// buildApart compiles each package on its own, so that an old one already installed does not stop the others.
const buildApart = " --use-pep517"

// undo goes back to the recipe before the retry when the retry did worse: a system that did not start is nearer to work
// than one that does not build. It returns the failure to go on from.
func (e *era) undo(rc *recipe.Recipe, f *sandbox.Failure) *sandbox.Failure {
	if e.before == nil {
		return f
	}
	before, failure := e.before, e.failure
	e.before = nil
	if failure.Stage != sandbox.StageStart || f.Stage == sandbox.StageStart {
		return f
	}
	*rc = *before
	return failure
}

// answered reports whether the dev already said how to build the component: that is not changed.
func answered(rc recipe.Recipe, component string) bool {
	return rc.Answers["build."+component] != "" || rc.Answers["version."+component] != ""
}

// oldPipenv is the last Pipenv that every Python of the table runs. Railpack installs it for a project with a Pipfile,
// although nothing uses it here, and the one of today stops with an older Python.
const oldPipenv = "pipx:pipenv@2024.4.1"

// installEra changes the installation and the version of Python of the component at dir, and reports whether that
// changes anything.
func installEra(c *recipe.Component, dir string, date time.Time) bool {
	args := eraPackages(dir)
	if args == "" {
		return false
	}
	packages := installedText(dir)
	version := pythonOf(timeOf(packages, date))
	if version == pythonOf(time.Time{}) && allPinned(dir) {
		return false
	}
	install := pipInstall(date)
	oldest := version == pythonReleases[0].version && !choosesPython(dir)
	setInstall(c, newVenv+install.prepare+overrides(packages, oldest)+" && "+install.command+" "+args)
	addLibraries(c, packages+args)
	if fileExists(filepath.Join(dir, "Pipfile")) {
		setVar(&c.BuildEnv, railpackPackages, oldPipenv)
	}
	if !choosesPython(dir) {
		setVar(&c.BuildEnv, runtimeVars["python"], version)
		requirePython(c, dir)
	}
	return true
}

// oldPillow matches the versions of Pillow without compiled files for any Python that the build can install.
var oldPillow = regexp.MustCompile(`\bpillow\s*==\s*[1-7]\.`)

// addLibraries adds the system libraries that Pillow needs when it has to be compiled, there and to run.
func addLibraries(c *recipe.Component, packages string) {
	if !oldPillow.MatchString(strings.ToLower(packages)) {
		return
	}
	installSystem(c, "libjpeg-dev", "zlib1g-dev", "libfreetype-dev", "libxcb1")
}

// eraPackages returns what the installer reads the packages from, in the order of Railpack, or "" when the tool of the
// project already fixes every version or only itself can read them.
func eraPackages(dir string) string {
	switch pythonManifest(dir) {
	case requirementsFile:
		return "-r " + requirementsFile
	case "pyproject.toml":
		for _, lock := range []string{"uv.lock", "poetry.lock", "pdm.lock"} {
			if fileExists(filepath.Join(dir, lock)) {
				return ""
			}
		}
		if projectTable.MatchString(readFile(dir, "pyproject.toml")) {
			return "-r pyproject.toml"
		}
	case "Pipfile":
		return strings.Join(pipfilePins(dir), " ")
	}
	return ""
}

var (
	// projectTable matches the standard list of dependencies, the only one that is not of a tool.
	projectTable = regexp.MustCompile(`(?m)^dependencies\s*=\s*\[`)
	// unpinned matches a line of a requirements file that does not fix its version, or that includes another.
	unpinned = regexp.MustCompile(`(?m)^[ \t]*[^#\s=][^=\n]*$`)
	pinned   = regexp.MustCompile(`^==[0-9A-Za-z.+!-]+$`)
	// otherSystem matches the markers of the packages that a Linux with a Python of these years does not need.
	otherSystem = regexp.MustCompile(`==\s*'(?:win32|nt|Windows|darwin)'|` +
		`python_version\s*<=?\s*'3\.[0-8]'|python_version\s*<\s*'3(?:\.9)?'`)
)

func allPinned(dir string) bool {
	return pythonManifest(dir) == requirementsFile && !unpinned.MatchString(readFile(dir, requirementsFile))
}

// pipfilePins returns the packages of Pipfile.lock, or nil when some of them does not come from PyPI. The tool that
// reads that file needs a newer Python than the one of the project.
func pipfilePins(dir string) []string {
	var lock struct {
		Default map[string]struct {
			Version, Markers string
		} `json:"default"`
	}
	if json.Unmarshal([]byte(readFile(dir, "Pipfile.lock")), &lock) != nil {
		return nil
	}
	var out []string
	for name, p := range lock.Default {
		if otherSystem.MatchString(strings.ReplaceAll(p.Markers, `"`, "'")) {
			continue
		}
		if !pinned.MatchString(p.Version) || !packagePin.MatchString(name) {
			return nil
		}
		out = append(out, name+p.Version)
	}
	slices.Sort(out)
	return out
}

var packagePin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// pythonChoice matches the version of Python in the files where Railpack reads it.
var pythonChoice = regexp.MustCompile(`(?m)^\s*(?:python-)?\d+\.\d+|^\s*python(?:_full)?_version\s*=`)

func choosesPython(dir string) bool {
	return slices.ContainsFunc([]string{".python-version", "runtime.txt", "Pipfile"}, func(name string) bool {
		return pythonChoice.MatchString(readFile(dir, name))
	})
}

// requirementsFile is the manifest that wins over the others.
const requirementsFile = "requirements.txt"

// pythonManifest returns the manifest that Railpack installs the packages of dir from, or "".
func pythonManifest(dir string) string {
	switch {
	case fileExists(filepath.Join(dir, requirementsFile)):
		return requirementsFile
	case strings.Contains(readFile(dir, "pyproject.toml"), "dependencies"): // many only configure a tool
		return "pyproject.toml"
	case fileExists(filepath.Join(dir, "Pipfile")):
		return "Pipfile"
	}
	return ""
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// readFile returns the content of the file of dir, or "".
func readFile(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return string(analysis.DecodeText(data))
}

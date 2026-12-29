package cascade

import (
	"cmp"
	"context"
	"encoding/base64"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/pypi"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ownRequirements is the list of packages that Bunji writes in the image. It is next to the one of the project, so the
// other files that a line includes are found.
const ownRequirements = "/app/.bunji-requirements.txt"

// maxLists is how many times the list of a component is written: each build only names the first package that fails.
const maxLists = 4

var (
	// anyRequirement matches a line that says something to the installer: a package, an option or an address.
	anyRequirement = regexp.MustCompile(`^(?:-|\.|https?:|git\+|file:|` +
		`[A-Za-z0-9][\w.-]*\s*(?:$|[\[=<>~!@;#( ,\\]|--hash))`)
	// notBuilt matches the package whose build failed, as uv and pip say it.
	notBuilt = regexp.MustCompile("Failed to build `?([\\w.-]+)==([\\w.!+-]+)`?|" +
		`Failed building wheel for ([\w.-]+)|Failed to build(?: installable wheels for)? ([\w.-]+)\s*$`)
)

// writePublishedList writes again the list of packages of a Python component whose installation failed, with what was
// published for this system and its Python: it leaves out what is not a requirement and the packages of other systems,
// and raises the versions that cannot be installed to the next one that can.
func (c Cascade) writePublishedList(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure,
	e *era) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if c.Index == nil || f.Stage != sandbox.StageBuild || i < 0 || len(e.lists[f.Component]) >= maxLists ||
		answered(*rc, f.Component) {
		return false
	}
	x := &rc.Components[i]
	dir := filepath.Join(src, filepath.FromSlash(x.Path))
	command := cmp.Or(x.BuildEnv[railpackInstallCmd], plainInstall)
	from := readsList.FindString(command)
	if x.Language != "python" || pythonManifest(dir) != requirementsFile || from == "" {
		return false
	}
	python := cmp.Or(x.BuildEnv[runtimeVars["python"]], pythonReleases[len(pythonReleases)-1].version)
	list, changes, err := c.publishedList(ctx, readFile(dir, requirementsFile), python, e.fail(f))
	if err != nil {
		c.logger().WarnContext(ctx, "the packages could not be looked up", "component", x.Name, "error", err)
	}
	if err != nil || len(changes) == 0 {
		return false
	}
	command = ownList.ReplaceAllString(command, "")
	command = strings.ReplaceAll(command, from, " -r "+ownRequirements)
	write := "echo " + base64.StdEncoding.EncodeToString([]byte(list)) + " | base64 -d > " + ownRequirements + " && "
	if write+command == x.BuildEnv[railpackInstallCmd] {
		return false
	}
	c.logger().InfoContext(ctx, "the list of packages is written again with what was published", "component", x.Name,
		"changes", changes)
	setInstall(x, write+command)
	return true
}

var (
	// readsList matches the option that reads the list, of the project or of Bunji.
	readsList = regexp.MustCompile(` -r (?:` + regexp.QuoteMeta(ownRequirements) + `|` +
		regexp.QuoteMeta(linuxRequirements) + `|` + regexp.QuoteMeta(requirementsFile) + `)\b`)
	// ownList matches the order that writes the list of Bunji.
	ownList = regexp.MustCompile(`^echo [\w+/=]+ \| base64 -d > ` + regexp.QuoteMeta(ownRequirements) + ` && `)
)

// fail notes the packages whose build failed and returns all the ones of the component so far: the list is written
// each time from the one of the project.
func (e *era) fail(f *sandbox.Failure) []string {
	if e.lists == nil {
		e.lists = map[string][][]string{}
	}
	e.lists[f.Component] = append(e.lists[f.Component], failedPackages(f.Log))
	return slices.Concat(e.lists[f.Component]...)
}

// failedPackages returns the names of the packages whose build failed.
func failedPackages(log string) []string {
	var out []string
	for line := range strings.Lines(log) {
		if m := notBuilt.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			out = append(out, plainName(cmp.Or(m[1], m[3], m[4])))
		}
	}
	return out
}

func plainName(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "-", ".", "-").Replace(name))
}

// publishedList returns the list of packages that can be installed and what it changed.
func (c Cascade) publishedList(ctx context.Context, list, python string, failed []string) (string, []string, error) {
	var out strings.Builder
	var changes []string
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !anyRequirement.MatchString(line) {
			changes = append(changes, "without "+line)
			continue
		}
		m := fixedRequirement.FindStringSubmatch(line)
		if m == nil {
			out.WriteString(line + "\n")
			continue
		}
		broken := slices.Contains(failed, plainName(m[1]))
		change, err := c.Index.Repair(ctx, pypi.Pin{Name: m[1], Version: m[2]}, python, broken)
		switch {
		case err != nil:
			return "", nil, err
		case change.Drop:
			changes = append(changes, "without "+m[1])
			continue
		case change.Version != "":
			changes = append(changes, m[1]+" "+m[2]+" to "+change.Version)
			line = strings.Replace(line, m[2], change.Version, 1)
		}
		out.WriteString(line + "\n")
	}
	return out.String(), changes, nil
}

package cascade

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/pypi"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// PythonIndex answers from the packages that were published what a project does not say.
type PythonIndex interface {
	// Python returns the version of versions that most of pins were published for, and how many do not fit it.
	Python(ctx context.Context, pins []pypi.Pin, versions []string) (version string, misses int, err error)
	// Repair says how to install a pin with a version of Python; failed is set when its build has just failed.
	Repair(ctx context.Context, p pypi.Pin, python string, failed bool) (pypi.Change, error)
	// PackageOf returns the package that has a module, or "".
	PackageOf(ctx context.Context, module string) (string, error)
}

// fixedRequirement matches a requirement with a fixed version: name[extra]==1.2.3.
var fixedRequirement = regexp.MustCompile(`(?m)^\s*([A-Za-z0-9][\w.-]*)(?:\[[^\]]*\])?\s*` +
	`===?\s*([0-9][\w.!+-]*)\s*(?:$|[;#\s\\])`)

// pinsOf returns the packages whose version the project at dir fixes.
func pinsOf(dir string) []pypi.Pin {
	text := installedText(dir) + "\n" + strings.Join(pipfilePins(dir), "\n")
	var out []pypi.Pin
	for _, m := range fixedRequirement.FindAllStringSubmatch(text, -1) {
		if p := (pypi.Pin{Name: m[1], Version: m[2]}); !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// usePublishedPython changes, once, the version of Python of a component that failed for the newest one that its fixed
// packages were published for. A package of code of C does not compile with a Python of after its day, and one that
// says the versions it runs with refuses the others: the date of the project does not tell, since a new project may
// fix old packages (flask-user-authentication).
func (c Cascade) usePublishedPython(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure,
	e *era) bool {
	if c.Index == nil || e.published[f.Component] {
		return false
	}
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || rc.Components[i].Language != "python" || answered(*rc, f.Component) {
		return false
	}
	x := &rc.Components[i]
	dir := filepath.Join(src, filepath.FromSlash(x.Path))
	pins := pinsOf(dir)
	if len(pins) == 0 || choosesPython(dir) {
		return false
	}
	if e.published == nil {
		e.published = map[string]bool{}
	}
	e.published[f.Component] = true
	var versions []string
	for _, r := range slices.Backward(pythonReleases) {
		versions = append(versions, r.version)
	}
	now := x.BuildEnv[runtimeVars["python"]]
	if now == "" {
		now = versions[0]
	}
	version, misses, err := c.Index.Python(ctx, pins, versions)
	if err != nil {
		c.logger().WarnContext(ctx, "the packages could not be looked up", "component", x.Name, "error", err)
		return false
	}
	if version == "" || version == now {
		return false
	}
	c.logger().InfoContext(ctx, "using the Python that the packages were published for", "component", x.Name,
		"version", version, "before", now, "misses", misses)
	setVar(&x.BuildEnv, runtimeVars["python"], version)
	return true
}

// installFound installs the packages of the modules that the code uses and that no known name explains. It returns the
// ones that nobody has.
func (c Cascade) installFound(ctx context.Context, rc *recipe.Recipe, src string, modules []string) []string {
	if c.Index == nil {
		return modules
	}
	var lost []string
	for _, module := range modules {
		if !c.installModule(ctx, rc, src, "", module) {
			lost = append(lost, module)
		}
	}
	return lost
}

// installModule installs in component, or in all of the Python ones when it is empty, the package that has module.
func (c Cascade) installModule(ctx context.Context, rc *recipe.Recipe, src, component, module string) bool {
	if c.Index == nil {
		return false
	}
	name, err := c.Index.PackageOf(ctx, module)
	if err != nil {
		c.logger().WarnContext(ctx, "the package of a module could not be looked up", "module", module, "error", err)
	}
	if name == "" {
		return false
	}
	done := false
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Language != "python" || component != "" && x.Name != component {
			continue
		}
		if installToo(x, filepath.Join(src, filepath.FromSlash(x.Path)), name) {
			c.logger().InfoContext(ctx, "installing the package of a module", "component", x.Name, "module", module,
				"package", name)
			done = true
		}
	}
	return done
}

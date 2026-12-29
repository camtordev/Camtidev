package cascade

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// endedWell matches a container that ended without an error, in the words of docker compose.
var endedWell = regexp.MustCompile(`container \S+?-([a-z0-9][\w.-]*)-\d+ exited \(0\)`)

// dropIdle takes out of the system a component that ended by itself and without an error: it is not a server, but a
// folder with a manifest and nothing to run, as the package.json that keeps the tools of the whole repository, and
// its end stopped the others (Rent-management-system). The ones that the gateway needs stay.
func (c Cascade) dropIdle(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	if f.Stage != sandbox.StageStart || len(rc.Components) < 2 || f.Err == nil {
		return false
	}
	for _, m := range endedWell.FindAllStringSubmatch(f.Err.Error(), -1) {
		i := namedBy(m[1], rc.Components)
		if i < 0 || routed(rc.Gateway, rc.Components[i].Name) {
			continue
		}
		name := rc.Components[i].Name
		c.logger().InfoContext(ctx, "a component has nothing to run, going on without it", "component", name)
		rc.Components = slices.Delete(rc.Components, i, i+1)
		rc.Processes = slices.DeleteFunc(rc.Processes, func(p recipe.Process) bool { return p.Component == name })
		if rc.Scheduler != nil && rc.Scheduler.Component == name {
			rc.Scheduler = nil
		}
		if rc.Health.Component == name {
			rc.Health = recipe.Health{}
			rc.Normalize()
		}
		return true
	}
	return false
}

// namedBy returns the component of a container, or -1. The name of the container may begin with a part of the one of
// its project; of two components that fit, as app and web-app, it is the one with the longest name.
func namedBy(container string, components []recipe.Component) int {
	best := -1
	for i, x := range components {
		fits := container == x.Name || strings.HasSuffix(container, "-"+x.Name)
		if fits && (best < 0 || len(x.Name) > len(components[best].Name)) {
			best = i
		}
	}
	return best
}

// routed reports whether the gateway sends requests to a component.
func routed(g *recipe.Gateway, name string) bool {
	return g != nil && (g.Default == name ||
		slices.ContainsFunc(g.Routes, func(r recipe.Route) bool { return r.Component == name }))
}

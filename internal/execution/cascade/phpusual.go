package cascade

import (
	"context"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// usualExtensions are the ones that the servers of PHP have, whatever the application is. A project often uses them
// without saying so, and says that they are missing only when it runs, in a page or in a command: planvio and internara
// refused to be installed. An image that looks like a server needs no list of the ways to say it.
var usualExtensions = []string{"bcmath", "exif", "gd", "intl", "zip"}

// withUsualExtensions adds them to the PHP components and returns the extensions that each one had, to go back to them
// when the image cannot be built with the others.
func withUsualExtensions(rc *recipe.Recipe) map[string]string {
	needed := map[string]string{}
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Language != "php" {
			continue
		}
		needed[x.Name] = x.BuildEnv[railpackPHPExtensions]
		have := strings.FieldsFunc(needed[x.Name], func(r rune) bool { return r == ',' || r == ' ' })
		for _, ext := range usualExtensions {
			if !slices.Contains(have, ext) {
				have = append(have, ext)
			}
		}
		if sandbox.HasRedis(*rc) && !slices.Contains(have, "redis") {
			have = append(have, "redis") // the client of Laravel, which no composer.json has to name
		}
		slices.Sort(have)
		setVar(&x.BuildEnv, railpackPHPExtensions, strings.Join(have, ","))
	}
	return needed
}

// onlyNeededExtensions goes back, once, to the extensions that the project asks for when its image cannot be built with
// the usual ones too.
func (c Cascade) onlyNeededExtensions(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure, retry *era) bool {
	needed, ok := retry.needed[f.Component]
	if !ok || f.Stage != sandbox.StageBuild {
		return false
	}
	delete(retry.needed, f.Component)
	changed := false
	for i := range rc.Components {
		if x := &rc.Components[i]; x.Name == f.Component && x.BuildEnv[railpackPHPExtensions] != needed {
			if needed == "" {
				delete(x.BuildEnv, railpackPHPExtensions)
			} else {
				x.BuildEnv[railpackPHPExtensions] = needed
			}
			changed = true
		}
	}
	if changed {
		c.logger().InfoContext(ctx, "the image is built only with the extensions that the project asks for",
			"component", f.Component)
	}
	return changed
}

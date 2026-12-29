package cascade

import "github.com/camtordev/bunji/internal/execution/recipe"

// configureGo compiles the Go components as Go itself does when there is a compiler of C: Railpack turns cgo off, and
// the packages that need it, as the usual driver of SQLite, compile without a warning and fail when they run.
func configureGo(rc *recipe.Recipe) {
	for i := range rc.Components {
		if x := &rc.Components[i]; x.Language == "go" {
			setVar(&x.BuildEnv, "CGO_ENABLED", "1")
		}
	}
}

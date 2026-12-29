package cascade

import (
	"context"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// noEnvFile matches the failures of the loaders of the .env of any language, which name the file and say in their
// words that it is not there.
var noEnvFile = regexp.MustCompile(`(?im)^.*(?:` +
	`(?:could not (?:find|open|read|load)|unable to (?:find|open|read|load)|cannot (?:find|open|read|load)|missing)` +
	`\b.*[\s/'"\[]\.env\b(?:[^.\w]|$)|` +
	`[\s/'"\[]\.env\b[^.\w\n].*(?:no such file|not found|not exist|missing|ENOENT)|` +
	`ENOENT.*[\s/'"\[]\.env\b(?:[^.\w]|$)).*$`)

// giveEnvFile gives, once, an empty .env to a component that does not start without the file.
func (c Cascade) giveEnvFile(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	if f.Stage != sandbox.StageStart || !noEnvFile.MatchString(f.Log) {
		return false
	}
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Name != f.Component || x.Env[sandbox.EnvFileEnv] != "" {
			continue
		}
		c.logger().InfoContext(ctx, "the application wants its .env, with an empty one", "component", x.Name)
		setVar(&x.Env, sandbox.EnvFileEnv, "1")
		return true
	}
	return false
}

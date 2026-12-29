package cascade

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// useRailsSecrets gives the key of the sandbox to the Ruby components whose code stops without the secrets that their
// author did not publish.
func (c Cascade) useRailsSecrets(ctx context.Context, rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Language != "ruby" {
			continue
		}
		secrets, err := sandbox.RailsSecrets(src, x.Path)
		if err != nil {
			c.logger().WarnContext(ctx, "secrets of Rails not read", "component", x.Name, "error", err)
		}
		if len(secrets) > 0 {
			c.logger().InfoContext(ctx, "fictitious secrets of Rails", "component", x.Name, "secrets", len(secrets))
			setVar(&x.Env, sandbox.RailsKeyEnv, sandbox.RailsKey)
			setVar(&x.BuildEnv, sandbox.RailsKeyEnv, sandbox.RailsKey)
		}
	}
}

// build builds rc with the secrets of the components that have the key of the sandbox, and then leaves the isolated
// copy as it was: the image already has them, and the later stages stop when the copy changes.
func (c Cascade) build(ctx context.Context, t sandbox.Target, rc recipe.Recipe) error {
	var errs []error
	value := func(name string) string { return cmp.Or(fictitiousValue(name), fictitiousText) }
	for _, x := range rc.Components {
		if x.Env[sandbox.RailsKeyEnv] != sandbox.RailsKey {
			continue
		}
		restore, err := sandbox.WriteRailsSecrets(t.SrcDir, x.Path, value, rand.Reader)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		defer func() {
			if err := restore(); err != nil {
				c.logger().WarnContext(ctx, "secrets of Rails not restored", "component", x.Name, "error", err)
			}
		}()
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return c.Launcher.Build(ctx, t, rc)
}

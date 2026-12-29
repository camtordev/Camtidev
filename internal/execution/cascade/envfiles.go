package cascade

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// writeEnvFiles writes in the isolated copy the env files that the compose file of the project names and that did not
// come with it. The variables are the ones of the example of the project and the ones that its code asks for, with the
// values of the sandbox and, for the rest, fictitious ones; the section environment of the compose file still wins. It
// returns the files that it wrote, which another way to start the project must not find.
func (c Cascade) writeEnvFiles(ctx context.Context, rc recipe.Recipe, t sandbox.Target) ([]string, error) {
	if rc.Method != recipe.MethodCompose || rc.Compose == nil {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(t.SrcDir, filepath.FromSlash(rc.Compose.File)))
	if err != nil {
		return nil, fmt.Errorf("cascade: read compose: %w", err)
	}
	pc, err := sandbox.ParseProjectCompose(data)
	if err != nil {
		return nil, err
	}
	var written []string
	for _, file := range pc.MissingEnvFiles(t.SrcDir, rc.Compose.File) {
		vars, err := c.envOfCompose(rc, t, path.Dir(file))
		if err != nil {
			return written, err
		}
		if err := sandbox.WriteEnvFile(t.SrcDir, file, vars); err != nil {
			return written, err
		}
		written = append(written, file)
		c.logger().InfoContext(ctx, "environment file of the compose file written", "file", file,
			"variables", len(vars))
	}
	return written, nil
}

// removeEnvFiles deletes from the isolated copy the files that writeEnvFiles wrote.
func removeEnvFiles(t sandbox.Target, files []string) error {
	var errs []error
	for _, file := range files {
		errs = append(errs, os.Remove(filepath.Join(t.SrcDir, filepath.FromSlash(file))))
	}
	return errors.Join(errs...)
}

// envOfCompose returns the variables for the code in dir.
func (c Cascade) envOfCompose(rc recipe.Recipe, t sandbox.Target, dir string) (map[string]string, error) {
	example, err := sandbox.ReadExample(t.SrcDir, dir)
	if err != nil {
		return nil, err
	}
	required, err := sandbox.RequiredVars(t.SrcDir, dir)
	if err != nil {
		return nil, err
	}
	// The recipe of a compose file declares no services, so nothing of the project is pointed to one of Bunji.
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Example: example, Required: required, Recipe: rc,
		Config: t.Config}, rand.Reader)
	if err != nil {
		return nil, err
	}
	for _, name := range env.Missing {
		// The ones of the example stay empty, as the author has them.
		inExample := slices.ContainsFunc(example, func(v sandbox.Var) bool { return v.Key == name })
		if value := fictitiousValue(name); value != "" && !inExample {
			env.Vars[name] = value
		}
	}
	return env.Vars, nil
}

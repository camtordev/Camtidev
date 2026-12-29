package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Generated file names inside the work directory.
const (
	generatedCompose = "compose.yml"
	overrideCompose  = "compose.override.yml"
)

// composeOf returns the compose driver of the recipe, without writing anything.
func (s *Sandbox) composeOf(t Target, rc recipe.Recipe) (*Compose, error) {
	if rc.Method == recipe.MethodCompose {
		if rc.Compose == nil {
			return nil, fmt.Errorf("sandbox: compose recipe without compose section")
		}
		original := filepath.Join(t.SrcDir, filepath.FromSlash(rc.Compose.File))
		return NewCompose(s.cmd, t.Project, filepath.Dir(original), original,
			filepath.Join(t.WorkDir, overrideCompose)), nil
	}
	return NewCompose(s.cmd, t.Project, "", filepath.Join(t.WorkDir, generatedCompose)), nil
}

// render writes the generated compose files of the recipe and returns its driver. For a Railpack
// recipe it also generates the environment of each component into envs.
func (s *Sandbox) render(t Target, rc recipe.Recipe, envs map[string]Env) (*Compose, error) {
	c, err := s.composeOf(t, rc)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(t.WorkDir, 0o750); err != nil {
		return nil, fmt.Errorf("sandbox: work dir: %w", err)
	}
	var data []byte
	if rc.Method == recipe.MethodCompose {
		data, err = s.renderOverride(c.Files[0], rc, t)
	} else {
		data, err = s.renderGenerated(t, rc, envs)
	}
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(c.Files[len(c.Files)-1], data, 0o600); err != nil {
		return nil, fmt.Errorf("sandbox: write compose: %w", err)
	}
	return c, nil
}

func (s *Sandbox) renderOverride(original string, rc recipe.Recipe, t Target) ([]byte, error) {
	raw, err := os.ReadFile(original)
	if err != nil {
		return nil, fmt.Errorf("sandbox: read compose: %w", err)
	}
	pc, err := ParseProjectCompose(raw)
	if err != nil {
		return nil, err
	}
	if pc.EnvPaths, err = pc.envPaths(t.SrcDir, t.WorkDir, rc.Compose.File); err != nil {
		return nil, err
	}
	return RenderOverride(pc, rc.Compose.WebService, rc.Compose.Port, t.RunID)
}

func (s *Sandbox) renderGenerated(t Target, rc recipe.Recipe, envs map[string]Env) ([]byte, error) {
	vars := map[string]map[string]string{}
	for _, c := range rc.Components {
		example, err := ReadExample(t.SrcDir, c.Path)
		if err != nil {
			return nil, err
		}
		required, err := RequiredVars(t.SrcDir, c.Path)
		if err != nil {
			return nil, err
		}
		env, err := GenerateEnv(EnvInput{Example: example, Required: required,
			Language: c.Language, Port: c.Port, Recipe: rc,
			Config: t.Config, Component: c.Env}, s.random)
		if err != nil {
			return nil, err
		}
		if c.Language == "ruby" {
			railsDatabases(env.Vars, rc, filepath.Join(t.SrcDir, filepath.FromSlash(c.Path)))
		}
		envs[c.Name] = env
		vars[c.Name] = env.Vars
	}
	if err := errors.Join(redirectMongo(rc, t.WorkDir, vars), redirectSQL(rc, t.WorkDir, vars),
		redirectRedis(rc, t.WorkDir, vars), listenForAll(rc, t.WorkDir, vars),
		writeEmptyEnvFile(t.WorkDir, vars), allowEarlyReads(t.WorkDir, vars),
		writeProjectSQL(rc, t)); err != nil {
		return nil, err
	}
	redirectPHP(rc, vars)
	if rc.Gateway != nil {
		caddy, err := Caddyfile(*rc.Gateway, rc.Components)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(t.WorkDir, CaddyfileName), caddy, 0o600); err != nil {
			return nil, fmt.Errorf("sandbox: write %s: %w", CaddyfileName, err)
		}
	}
	return RenderIsolated(t.Project, t.RunID, rc, vars, s.iso)
}

// ReadExample reads the example environment of the component directory, or of the project root, or none (see
// analysis.EnvExample).
func ReadExample(src, dir string) ([]Var, error) {
	for _, d := range []string{filepath.Join(src, dir), src} {
		name, data, err := ExampleFile(d)
		if err != nil {
			return nil, err
		}
		if name != "" {
			return parseExample(name, data), nil
		}
	}
	return nil, nil
}

// ExampleFile returns the name and the content of the example environment in the folder dir, or "" when it has none.
func ExampleFile(dir string) (string, []byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, nil
		}
		return "", nil, fmt.Errorf("sandbox: read %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	name := analysis.EnvExample(names)
	if name == "" {
		return "", nil, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", nil, fmt.Errorf("sandbox: read %s: %w", name, err)
	}
	return name, data, nil
}

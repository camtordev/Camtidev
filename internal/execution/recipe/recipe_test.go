package recipe_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/recipe"
)

func sample() recipe.Recipe {
	return recipe.Recipe{
		Key: "k1", LockHash: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Method: recipe.MethodRailpack,
		Components: []recipe.Component{{
			Name: "app", Path: ".", Framework: "laravel", Port: 8080,
			Env: map[string]string{"PORT": "8080"}, BuildEnv: map[string]string{"RAILPACK_START_CMD": "x"},
		}},
		Services: []recipe.Service{{Name: "db", Kind: recipe.KindDatabase, Engine: "mysql", Image: "mysql:8.4@sha256:1",
			Port: 3306, Healthcheck: []string{"CMD", "true"}}},
		Health:  recipe.Health{Component: "app", Path: "/login", TimeoutSeconds: 60},
		Answers: map[string]string{"env.FOO": "bar"},
	}
}

func TestEmbeddedSchemaIsCopy(t *testing.T) {
	published, err := os.ReadFile("../../../schemas/recipe.schema.json")
	require.NoError(t, err)
	assert.Equal(t, string(published), string(recipe.Schema()),
		"internal/execution/recipe/recipe.schema.json must be a copy of schemas/recipe.schema.json")
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x", recipe.FileName)
	require.NoError(t, recipe.Save(path, sample()))
	got, err := recipe.Load(path)
	require.NoError(t, err)
	want := sample()
	want.Version = recipe.FormatVersion
	assert.Equal(t, want, got)
	assert.True(t, got.Runnable())
}

func TestParseRejectsInvalid(t *testing.T) {
	tests := []struct{ name, yaml string }{
		{"no version", "method: railpack\n"},
		{"bad method", "version: 1\nmethod: magic\n"},
		{"bad port", "version: 1\ncomponents: [{name: app, path: ., port: 0}]\n"},
		{"unknown field", "version: 1\nfoo: 1\n"},
		{"bad health path", "version: 1\nhealth: {path: login}\n"},
		{"not yaml", "version: [\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := recipe.Parse([]byte(tt.yaml))
			require.ErrorIs(t, err, recipe.ErrInvalid)
		})
	}
}

func TestAnswersOnlyRecipeIsValidNotRunnable(t *testing.T) {
	r, err := recipe.Parse([]byte("version: 1\nanswers:\n  env.SUPPORT_EMAIL: a@b.c\n"))
	require.NoError(t, err)
	assert.False(t, r.Runnable())
	assert.Equal(t, "a@b.c", r.Answers["env.SUPPORT_EMAIL"])
}

func TestNormalizeDefaults(t *testing.T) {
	r := recipe.Recipe{Method: recipe.MethodCompose,
		Compose: &recipe.Compose{File: "c.yml", WebService: "web", Port: 80}}
	r.Normalize()
	assert.Equal(t, "/", r.Health.Path)
	assert.Equal(t, recipe.DefaultHealthTimeout, r.Health.TimeoutSeconds)
	assert.Equal(t, "web", r.Health.Component)
	assert.Equal(t, 80, r.WebPort())
}

func TestCloneIsDeep(t *testing.T) {
	r := sample()
	c := r.Clone()
	c.Components[0].Env["PORT"] = "1"
	c.Answers["x"] = "y"
	assert.Equal(t, "8080", r.Components[0].Env["PORT"])
	assert.NotContains(t, r.Answers, "x")
}

func TestLockHashTracksDependencyFiles(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	write("composer.json", "{}")
	write("app/main.php", "<?php")
	h1, err := recipe.LockHash(root)
	require.NoError(t, err)
	write("app/main.php", "<?php // changed")
	write("vendor/x/composer.json", "{\"ignored\":true}")
	h2, err := recipe.LockHash(root)
	require.NoError(t, err)
	assert.Equal(t, h1, h2, "source and vendored files do not change the hash")
	write("composer.lock", "{}")
	h3, err := recipe.LockHash(root)
	require.NoError(t, err)
	assert.NotEqual(t, h1, h3)

	r := recipe.Recipe{LockHash: h1}
	require.NoError(t, recipe.Check(r, h1))
	require.ErrorIs(t, recipe.Check(r, h3), recipe.ErrStale)
}

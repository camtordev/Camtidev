package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func TestEJE02_AnApplicationThatWantsItsEnvFile(t *testing.T) {
	for log, want := range map[string]bool{
		"DotEnvException: Could not find ./.env on the file system (working directory: /app)": true,
		"Error loading .env file: open .env: no such file or directory":                       true,
		"Unable to read any of the environment file(s) at [/app/.env].":                       true,
		"node: .env: not found": true,
		"Error: ENOENT: no such file or directory, open '/app/.env'": true,
		"Could not find ./.env.production":                           false,
		"loaded 12 variables from .env\nTable users not found":       false,
		"Cannot find module './config.env.js'":                       false,
	} {
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app"}}}
		f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: log}
		assert.Equal(t, want, Cascade{}.giveEnvFile(t.Context(), &rc, f), log)
		assert.Equal(t, want, rc.Components[0].Env[sandbox.EnvFileEnv] != "", log)
		assert.False(t, Cascade{}.giveEnvFile(t.Context(), &rc, f) && want, "only once: %s", log)
	}
}

func TestEJE02_GoCompilesWithC(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "api", Language: "go"},
		{Name: "web", Language: "python"}}}
	configureGo(&rc)
	assert.Equal(t, "1", rc.Components[0].BuildEnv["CGO_ENABLED"])
	assert.Empty(t, rc.Components[1].BuildEnv)
}

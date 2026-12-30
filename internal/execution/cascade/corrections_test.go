package cascade

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func threeParts() recipe.Recipe {
	return recipe.Recipe{Method: recipe.MethodRailpack,
		Components: []recipe.Component{{Name: "app"}, {Name: "web-app"}, {Name: "api"}},
		Gateway:    &recipe.Gateway{Default: "web-app", Routes: []recipe.Route{{Prefix: "/api", Component: "api"}}},
		Processes:  []recipe.Process{{Name: "p", Component: "app"}}}
}

func TestEJE02_AFolderWithNothingToRun(t *testing.T) {
	ended := func(name string, code string) *sandbox.Failure {
		return &sandbox.Failure{Stage: sandbox.StageStart, Component: recipe.GatewayName,
			Err: errors.New("container bunji-0a1b-" + name + "-1 exited (" + code + ")")}
	}
	rc := threeParts()
	assert.False(t, Cascade{}.dropIdle(t.Context(), &rc, ended("app", "1")), "it failed")
	assert.False(t, Cascade{}.dropIdle(t.Context(), &rc, ended("web-app", "0")), "the gateway needs it")
	assert.True(t, Cascade{}.dropIdle(t.Context(), &rc, ended("app", "0")))
	assert.Len(t, rc.Components, 2)
	assert.Empty(t, rc.Processes)
	alone := recipe.Recipe{Components: []recipe.Component{{Name: "app"}}}
	assert.False(t, Cascade{}.dropIdle(t.Context(), &alone, ended("app", "0")), "there is nothing else")
}

func TestEJE02_LaravelThatReadsBeforeItsMigrations(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Framework: "laravel"}}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
		Log: "SQLSTATE[42S02]: Base table or view not found: 1146 Table 'app.companies' doesn't exist"}
	assert.True(t, Cascade{}.allowEarlyReads(t.Context(), &rc, f))
	assert.False(t, Cascade{}.allowEarlyReads(t.Context(), &rc, f), "only once")
}

func TestEJE02_NamesOfTheComponents(t *testing.T) {
	assert.Equal(t, "app", componentName("."))
	assert.Equal(t, "lecture25-react-8sep-my-app", componentName("Lecture25(React)(8Sep)/my.app"))
	assert.Equal(t, "app", componentName("(日本)"))
	assert.Equal(t, "app-2", freeName("app", []recipe.Component{{Name: "app"}}))
}

type foundPackages []string

func (l foundPackages) Packages(context.Context, string, string) ([]string, error) { return l, nil }

func TestEJE02_LibraryThatTheLinkerDoesNotFind(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "python", Image: "x"}}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
		Log: "ImportError: libxcb.so.1: cannot open shared object file: No such file or directory"}
	c := Cascade{Libraries: foundPackages{"libgl1", "libxcb1"}}
	assert.True(t, c.addMissingLibrary(t.Context(), &rc, f))
	assert.Equal(t, "... libgl1 libxcb1", rc.Components[0].BuildEnv[aptVars[0]])
	assert.False(t, c.addMissingLibrary(t.Context(), &rc, f), "already there")
}

func TestEJE02_ComponentThatStoppedTheOthers(t *testing.T) {
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: recipe.GatewayName,
		Err: errors.New("container bunji-0a1b-web-app-1 exited (1)")}
	assert.Equal(t, "web-app", blame(threeParts(), f).Component)
	f.Err = errors.New("container bunji-0a1b-app-1 exited (0)")
	assert.Equal(t, recipe.GatewayName, blame(threeParts(), f).Component)
}

func TestEJE02_ProgramsOfWebpacker(t *testing.T) {
	c := recipe.Component{BuildEnv: map[string]string{railpackBuildCmd: "x && bundle exec rake assets:precompile"}}
	assert.NotEmpty(t, fixRuby(&c, "webpack binstubs not found."))
	assert.Equal(t, "x && "+webpackerBinstubs+" && bundle exec rake assets:precompile", c.BuildEnv[railpackBuildCmd])
	assert.Empty(t, fixRuby(&c, "webpack binstubs not found."), "only once")
}

func TestEJE02_MigrationThatFailsInTheTrace(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Framework: "laravel"}}}
	const log = "SQLSTATE[HY000]: General error: 1 no such column\n\n" +
		"app-1  | 2026-12-30T00:00:00Z   10  database/migrations/2025_11_02_005201_update_level.php:14\n" +
		"      Facade::__callStatic()\n"
	assert.True(t, Cascade{}.leaveMigrations(t.Context(), &rc, log))
	assert.False(t, Cascade{}.leaveMigrations(t.Context(), &rc, log), "only once")
}

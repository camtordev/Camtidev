package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: a version that the project fixes and that was published again later is still installed (PlayChess).
func TestEJE02_FixedVersionNewerThanTheProject(t *testing.T) {
	limit := "env CFLAGS=-fpermissive /app/.venv/bin/uv pip install --python " +
		"/app/.venv/bin/python --exclude-newer 2022-02-05"
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "python",
		BuildEnv: map[string]string{railpackInstallCmd: newVenv + " && " + limit + " -r requirements.txt"}}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: "hint: `atomicwrites` was filtered by " +
		"`exclude-newer` to only include packages uploaded before 2022-02-06T00:00:00Z. The requested version, " +
		"v1.3.0, was published at 2022-07-09T04:09:07.052Z."}
	c := Cascade{}

	require.True(t, c.allowNewer(context.Background(), &rc, f))
	command := rc.Components[0].BuildEnv[railpackInstallCmd]
	assert.Contains(t, command, limit+" --exclude-newer-package atomicwrites=2022-07-10 -r requirements.txt")
	assert.False(t, c.allowNewer(context.Background(), &rc, f), "each package once")

	// The package of another module keeps the same limits.
	require.True(t, installToo(&rc.Components[0], t.TempDir(), "phonenumbers"))
	assert.Contains(t, rc.Components[0].BuildEnv[railpackInstallCmd],
		limit+" --exclude-newer-package atomicwrites=2022-07-10 phonenumbers")
}

// HU-EJE-02: the failure that the gateway shows is of the only component behind it.
func TestEJE02_GatewayFailureOfTheOnlyComponent(t *testing.T) {
	one := recipe.Recipe{Components: []recipe.Component{{Name: "app"}}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: recipe.GatewayName}
	assert.Equal(t, "app", blame(one, f).Component)
	assert.Equal(t, recipe.GatewayName, f.Component, "the original stays")
	two := recipe.Recipe{Components: []recipe.Component{{Name: "web"}, {Name: "api"}}}
	assert.Same(t, f, blame(two, f))
}

// HU-EJE-02: the tables of the SQL file of the project are there before an application that stops without them
// (simple-node-blog).
func TestEJE02_TablesBeforeTheStart(t *testing.T) {
	db, _ := sandbox.DatabaseService("mysql")
	src := write(t, t.TempDir(), map[string]string{"sql/blog.sql": "CREATE TABLE settings (id INT);\n"})
	in := Input{Target: sandbox.Target{SrcDir: src}}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
		Log: "Error: ER_NO_SUCH_TABLE: Table 'app.settings' doesn't exist"}
	rc := recipe.Recipe{Services: []recipe.Service{db}}
	c := Cascade{}

	assert.True(t, c.loadTables(context.Background(), in, &rc, f))
	assert.False(t, c.loadTables(context.Background(), in, &rc, f), "only once")
	assert.NotEqual(t, db.Env, rc.Services[0].Env)

	none := recipe.Recipe{Services: []recipe.Service{db}}
	empty := Input{Target: sandbox.Target{SrcDir: t.TempDir()}}
	assert.False(t, c.loadTables(context.Background(), empty, &none, f), "the project has no SQL file")
	f.Log = "connection refused"
	assert.False(t, c.loadTables(context.Background(), in, &none, f))
}

// HU-EJE-02: a gem that runs a program of the system gets it (overcommit asks git for its version).
func TestEJE02_ProgramOfAGem(t *testing.T) {
	x := recipe.Component{Name: "app", Language: "ruby"}
	log := "git_version.rb:14:in ``': No such file or directory - git (Errno::ENOENT)"
	assert.Equal(t, "the program git", fixRuby(&x, log))
	for _, v := range aptVars {
		assert.Contains(t, x.BuildEnv[v], "git")
	}
	assert.Empty(t, fixRuby(&x, log), "only once")
	assert.Empty(t, fixRuby(&x, "No such file or directory - unknown (Errno::ENOENT)"))
}

// HU-EJE-02: the Maven of the image builds a project whose wrapper cannot download its own.
func TestEJE02_MavenWithoutItsWrapper(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "java",
		BuildEnv: map[string]string{railpackBuildCmd: javaHome + "sh mvnw" + mavenBuild}}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "wget: Failed to fetch https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven-3.9.16-bin.zip"}
	assert.True(t, Cascade{}.adjustJava(context.Background(), &rc, f))
	assert.Equal(t, "mvn"+mavenBuild, rc.Components[0].BuildEnv[railpackBuildCmd])
	assert.False(t, Cascade{}.adjustJava(context.Background(), &rc, f))
}

// HU-EJE-02: the styles and scripts of a PHP project are compiled with the Node of their time, also when it is another
// package that brings node-sass, and the start of the project is not touched (super-blog).
func TestEJE02_NodeOfAPHPProject(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{
		"package.json":      `{"scripts":{"prod":"mix"},"devDependencies":{"laravel-mix":"^2.0"}}`,
		"package-lock.json": `{"lockfileVersion":1,"dependencies":{"node-sass":{"version":"4.11.0"}}}`})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "php"}}}
	configureNode(&rc, Input{Target: sandbox.Target{SrcDir: src}, CommitDate: day(t, "2023-01-01")})
	assert.Equal(t, "10", rc.Components[0].BuildEnv[runtimeVars["node"]])
	assert.NotContains(t, rc.Components[0].BuildEnv, railpackStartCmd)
}

package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: the files of the browser get the variables that the example leaves empty, without which the library of an
// external service stops the page (ordering), and never an address.
func TestEJE02_PublicKeysOfTheBuild(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{"package.json": "{}", ".env.example": "PUSHER_APP_KEY=\n" +
		"PUSHER_APP_CLUSTER=mt1\nVITE_PUSHER_APP_KEY=\"${PUSHER_APP_KEY}\"\nVITE_PUSHER_HOST=\n" +
		"VITE_PUSHER_APP_CLUSTER=\"${PUSHER_APP_CLUSTER}\"\nVITE_API_URL=http://localhost:8000/api\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Path: ".", Language: "php"},
		{Path: ".", Language: "javascript"}, {Path: ".", Language: "python"}}}
	configurePublicKeys(&rc, src)
	assert.Equal(t, map[string]string{"VITE_PUSHER_APP_KEY": sampleKey, "VITE_PUSHER_APP_CLUSTER": "mt1"},
		rc.Components[0].BuildEnv)
	assert.Equal(t, map[string]string{"VITE_PUSHER_APP_KEY": sampleKey}, rc.Components[1].BuildEnv)
	assert.Empty(t, rc.Components[2].BuildEnv)
}

// HU-EJE-02: the packages that uv refuses are installed with pip (PlayChess, celery 4.3).
func TestEJE02_MetadataThatOnlyPipReads(t *testing.T) {
	uv := "env CFLAGS=-fpermissive /app/.venv/bin/uv pip install --python /app/.venv/bin/python " +
		"--exclude-newer 2022-02-05 --exclude-newer-package atomicwrites=2022-07-10"
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app",
		BuildEnv: map[string]string{railpackInstallCmd: "a && " + uv + " -r requirements.txt && " + uv + " six"}}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "Because celery==4.3.0 has invalid metadata and you require celery==4.3.0"}
	assert.True(t, Cascade{}.plainPip(context.Background(), &rc, f))
	assert.Contains(t, rc.Components[0].BuildEnv[railpackInstallCmd],
		"a && env CFLAGS=-fpermissive /app/.venv/bin/pip install --use-pep517 -r requirements.txt && "+
			"env CFLAGS=-fpermissive /app/.venv/bin/pip install --use-pep517 six")
	assert.False(t, Cascade{}.plainPip(context.Background(), &rc, f), "only once")
}

// HU-EJE-02: of a Maven project with several modules, the one with pages is built and started.
func TestEJE02_ModuleWithThePages(t *testing.T) {
	const start = "package x;\n@SpringBootApplication\npublic class A {}\n"
	src := write(t, t.TempDir(), map[string]string{
		"pom.xml":                                  "<modules>\n<module>email</module><module>main</module></modules>",
		"email/pom.xml":                            "<artifactId>spring-boot-starter-web</artifactId>",
		"email/src/main/java/x/A.java":             start,
		"main/pom.xml":                             "<modules><module>site</module></modules>",
		"main/site/pom.xml":                        "<artifactId>spring-boot-starter-thymeleaf</artifactId>",
		"main/site/src/main/java/x/A.java":         start,
		"common/pom.xml":                           "<project/>",
		"common/src/main/java/x/B.java":            "class B {}",
		"main/site/src/test/java/x/TestStart.java": start,
	})
	rc := recipe.Recipe{Components: []recipe.Component{{Path: ".", Language: "java"},
		{Path: "email", Language: "java"}}}
	configureJava(&rc, src)
	assert.Equal(t, "mvn"+mavenBuild+" && mkdir -p target && cp main/site/target/*.jar target/",
		rc.Components[0].BuildEnv[railpackBuildCmd])
	assert.Equal(t, runModule, rc.Components[0].BuildEnv[railpackStartCmd])
	assert.Empty(t, rc.Components[1].BuildEnv)
}

// HU-EJE-02: a Laravel whose Faker stops with the warnings of PHP 7.4 runs on 7.3 (super-blog), and no bar of the
// developer covers the pages.
func TestEJE02_OldFakerAndDebugBar(t *testing.T) {
	for faker, want := range map[string]version{"v1.8.0": php73, "v1.9.1": php74} {
		dir := write(t, t.TempDir(), map[string]string{"composer.json": `{"require":{"laravel/framework":"5.7.*"}}`,
			"composer.lock": `{"packages-dev":[{"name":"fzaninotto/faker","version":"` + faker + `"}]}`})
		v, ok := laravelPHP(dir, nil)
		assert.True(t, ok)
		assert.Equal(t, want, v)
		v, _ = laravelPHP(dir, []string{"^7.4"})
		assert.Equal(t, php74, v)
	}
	src := write(t, t.TempDir(), map[string]string{
		"a/composer.json": `{"require-dev":{"barryvdh/laravel-debugbar":"^3.8"}}`, "b/composer.json": `{}`})
	rc := recipe.Recipe{Components: []recipe.Component{{Path: "a", Language: "php"}, {Path: "b", Language: "php"}}}
	configurePHP(&rc, src)
	assert.Equal(t, "false", rc.Components[0].Env["DEBUGBAR_ENABLED"])
	assert.Empty(t, rc.Components[1].Env)
}

// HU-EJE-02: the programs of the gems find a Ruby that can be moved (rails-base-app).
func TestEJE02_RubyBesideItsPrograms(t *testing.T) {
	x := recipe.Component{Name: "app", Language: "ruby",
		BuildEnv: map[string]string{railpackInstallCmd: "bundle install"}}
	log := "/usr/local/bundle/bin/bundle: 6: exec: /usr/local/bundle/bin/ruby: not found"
	assert.NotEmpty(t, fixRuby(&x, log))
	assert.Equal(t, gemRuby+" && bundle install", x.BuildEnv[railpackInstallCmd])
	assert.Empty(t, fixRuby(&x, log), "only once")
}

// HU-EJE-02: a folder that the settings write with another case is found (hotel-django).
func TestEJE02_FolderWithAnotherCase(t *testing.T) {
	c := python(t, "django", day(t, "2021-03-07"), map[string]string{"HMS/manage.py": managePy,
		"HMS/HMS/settings.py":  "TEMPLATES = [{'DIRS': [BASE_DIR, \"templates\"]}]\nSTATICFILES_DIRS = ['static']\n",
		"HMS/Templates/a.html": "", "HMS/static/a.css": ""})
	assert.Equal(t, "cd HMS && ln -sfn Templates templates; "+runDjango, c.BuildEnv[railpackStartCmd])
}

// HU-EJE-02: the modules of a Maven project that its root builds are not components of their own (spring-realworld).
func TestEJE02_ModulesAreNotComponents(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{
		"pom.xml":                      "<modules><module>web</module><module>lib</module></modules>",
		"web/pom.xml":                  "<artifactId>spring-boot-starter-web</artifactId>",
		"web/src/main/java/x/App.java": "@SpringBootApplication\nclass App {}\n",
		"lib/pom.xml":                  "<project/>", "ui/package.json": "{}"})
	all := []analysis.Component{{Path: ".", Language: "java"}, {Path: "lib", Language: "java"},
		{Path: "ui", Language: "javascript"}, {Path: "web", Language: "java"}}
	assert.Equal(t, []analysis.Component{all[0], all[2]}, withoutModules(src, all))
	assert.Equal(t, all, withoutModules(t.TempDir(), all))
}

// HU-EJE-02: Rails with Vite has its scripts compiled before it starts (rails-base-app).
func TestEJE02_RailsWithVite(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{"yarn.lock": ""})
	assert.Contains(t, buildRails(dir, "gem 'vite_rails'"),
		"--production=false && bundle exec vite build --mode=development")
	assert.NotContains(t, buildRails(dir, "gem 'rails'"), "vite")
}

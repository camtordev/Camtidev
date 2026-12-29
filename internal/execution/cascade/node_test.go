package cascade

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// node configures one component with those files and returns it.
func node(t *testing.T, framework string, commit time.Time, files map[string]string) recipe.Component {
	t.Helper()
	rc := recipe.Recipe{Components: []recipe.Component{
		{Name: "app", Path: ".", Language: "javascript", Framework: framework}}}
	configureNode(&rc, Input{Target: sandbox.Target{SrcDir: write(t, t.TempDir(), files)}, CommitDate: commit})
	return rc.Components[0]
}

// HU-EJE-02: a component of Node is built with the version that its project fixes, else with the one of the day of its
// last commit within what the project, its lock file and its packages allow.
func TestEJE02_NodeOfTheProject(t *testing.T) {
	const lock2 = `{"lockfileVersion":2,"packages":{"node_modules/vite":{"version":"4.0.0",` +
		`"engines":{"node":"^14.18.0 || >=16.0.0"}},"node_modules/new":{"engines":{"node":">=18"}}}}`
	for name, c := range map[string]struct {
		date  string
		files map[string]string
		want  string
	}{
		"before any":    {"2016-01-01", map[string]string{"package.json": `{}`}, "8"},
		"of its day":    {"2021-05-08", map[string]string{"package.json": `{}`}, "14"},
		"today":         {"2026-05-08", map[string]string{"package.json": `{}`}, ""},
		"no date":       {"", map[string]string{"package.json": `{}`}, ""},
		"nvmrc":         {"2019-05-08", map[string]string{"package.json": `{}`, ".nvmrc": "v10.15.0\n"}, ""},
		"tool-versions": {"2019-05-08", map[string]string{"package.json": `{}`, ".tool-versions": "nodejs 11.1.0"}, ""},
		"range": {"2021-05-08", map[string]string{"package.json": `{"engines":{"node":"^10 || 12.x"}}`},
			"12"},
		"open range":      {"2019-01-08", map[string]string{"package.json": `{"engines":{"node":">=6.0"}}`}, "10"},
		"newer range":     {"2019-01-08", map[string]string{"package.json": `{"engines":{"node":">= 16"}}`}, "16"},
		"older than any":  {"2019-01-08", map[string]string{"package.json": `{"engines":{"node":"6.x"}}`}, "8"},
		"exact":           {"2019-01-08", map[string]string{"package.json": `{"engines":{"node":"9.11.1"}}`}, ""},
		"list of engines": {"2019-01-08", map[string]string{"package.json": `{"engines":["node >= 0.6"]}`}, "10"},
		"webpack 4": {"", map[string]string{"package.json": `{"devDependencies":{"webpack":"^4.41.0"}}`},
			"16"},
		"node-sass": {"2022-11-08", map[string]string{"package.json": `{"dependencies":{"node-sass":"^4.9.0"}}`}, "14"},
		"locked node-sass": {"2022-11-08", map[string]string{"package.json": `{"dependencies":{"node-sass":"^4.9.0"}}`,
			"yarn.lock": "node-sass@^4.9.0:\n  version \"4.9.3\"\n"}, "10"},
		"lock of npm 7": {"2020-11-08", map[string]string{"package.json": `{"devDependencies":{"vite":"4"}}`,
			"package-lock.json": lock2}, "16"},
		"packages of the lock": {"2022-05-08", map[string]string{"package.json": `{"dependencies":{"new":"1"}}`,
			"package-lock.json": lock2}, "18"},
	} {
		var commit time.Time
		if c.date != "" {
			commit = day(t, c.date)
		}
		assert.Equal(t, c.want, node(t, "express", commit, c.files).BuildEnv["RAILPACK_NODE_VERSION"], name)
	}
}

// HU-EJE-02: webpack 4 needs the old algorithms of OpenSSL in a Node that turned them off, and an older Node does not
// know that option.
func TestEJE02_OldWebpackInANewNode(t *testing.T) {
	const cra = `{"dependencies":{"react-scripts":"4.0.3"}`
	c := node(t, "create-react-app", time.Time{},
		map[string]string{"package.json": cra + `,"engines":{"node":">=18"}}`})
	assert.Equal(t, map[string]string{"RAILPACK_NODE_VERSION": "18", "NODE_OPTIONS": "--openssl-legacy-provider"},
		c.BuildEnv)
	c = node(t, "create-react-app", day(t, "2023-05-08"), map[string]string{"package.json": cra + "}"})
	assert.Equal(t, "16", c.BuildEnv["RAILPACK_NODE_VERSION"])
	assert.NotContains(t, c.BuildEnv, "NODE_OPTIONS")
}

// HU-EJE-02: without a lock file npm only sees the packages of the time of the project, and the tools that its scripts
// use and no manifest names are installed. A lock file or another tool keeps its own installation.
func TestEJE02_InstallsNodePackages(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no lock":  {map[string]string{"package.json": `{}`}, "npm install --before=2019-05-09"},
		"lock":     {map[string]string{"package.json": `{}`, "package-lock.json": `{}`}, ""},
		"yarn":     {map[string]string{"package.json": `{"scripts":{"build":"tsc"}}`, "yarn.lock": ""}, ""},
		"corepack": {map[string]string{"package.json": `{"packageManager":"pnpm@9.1.0"}`}, ""},
		"missing tools": {map[string]string{"package-lock.json": `{}`, "package.json": `{"scripts":{` +
			`"build":"npm run clean && cross-env NODE_ENV=production webpack --x","clean":"rimraf dist"},` +
			`"devDependencies":{"webpack":"^5.0.0"}}`},
			"sh -c 'npm install && npm install --no-save cross-env rimraf'"},
	} {
		got := node(t, "express", day(t, "2019-05-08"), c.files)
		assert.Equal(t, c.want, got.BuildEnv["RAILPACK_NODE_NPM_INSTALL"], name)
	}
	c := node(t, "express", day(t, "2019-05-08"), map[string]string{"package.json": `{}`, "yarn.lock": ""})
	assert.Equal(t, "true", c.BuildEnv["YARN_IGNORE_ENGINES"])
}

// HU-EJE-06: a server starts with node when the program that watches its files is not installed or leaves it in the
// background, and from its main file when the package does not say how.
func TestEJE06_StartsNode(t *testing.T) {
	for name, c := range map[string]struct {
		files          map[string]string
		start, install string
	}{
		"nodemon":          {map[string]string{"package.json": `{"scripts":{"start":"nodemon app"}}`}, "node app", ""},
		"nodemon, no file": {map[string]string{"package.json": `{"scripts":{"start":"nodemon"}}`}, "node .", ""},
		"installed nodemon": {map[string]string{"package.json": `{"scripts":{"start":"nodemon a"},` +
			`"devDependencies":{"nodemon":"1"}}`}, "", ""},
		"variables": {map[string]string{"package.json": `{"scripts":{"start":"cross-env A=1 nodemon bin/www"}}`},
			"A=1 node bin/www", ""},
		"options": {map[string]string{"package.json": `{"scripts":{"start":"nodemon -w src src/a.js"}}`}, "",
			"sh -c 'npm install && npm install --no-save nodemon'"},
		"typescript": {map[string]string{"package.json": `{"scripts":{"start":"ts-node src/a.ts"}}`}, "",
			"sh -c 'npm install && npm install --no-save ts-node typescript'"},
		"daemon": {map[string]string{"package.json": `{"scripts":{"start":"pm2 start a.js"},` +
			`"dependencies":{"pm2":"4"}}`},
			"node a.js", ""},
		"its own":   {map[string]string{"package.json": `{"scripts":{"start":"node a.js"}}`}, "", ""},
		"no script": {map[string]string{"package.json": `{"main":"index.js"}`, "server.js": ""}, "node server.js", ""},
		"main":      {map[string]string{"package.json": `{"main":"a"}`, "a.js": "", "server.js": ""}, "", ""},
		"quotes":    {map[string]string{"package.json": `{"scripts":{"start":"A='1 2' nodemon a"}}`}, "", ""},
	} {
		got := node(t, "express", time.Time{}, c.files)
		assert.Equal(t, c.start, got.BuildEnv[railpackStartCmd], name)
		assert.Equal(t, c.install, got.BuildEnv[railpackNpmInstall], name)
	}
}

// HU-EJE-02: Railpack serves the files that Vue CLI compiles, in the folder of its configuration.
func TestEJE02_ServesVue(t *testing.T) {
	const pkg = `{"scripts":{"serve":"vue-cli-service serve","build":"vue-cli-service build"},` +
		`"devDependencies":{"@vue/cli-service":"^5.0.0"}}`
	c := node(t, "vue", time.Time{}, map[string]string{"package.json": pkg})
	assert.Equal(t, map[string]string{"RAILPACK_SPA_OUTPUT_DIR": "dist"}, c.BuildEnv)
	c = node(t, "vue", time.Time{}, map[string]string{"package.json": pkg, "vue.config.js": "outputDir: 'out/web'"})
	assert.Equal(t, "out/web", c.BuildEnv["RAILPACK_SPA_OUTPUT_DIR"])
	c = node(t, "vue", time.Time{}, map[string]string{"package.json": pkg, "vue.config.js": "outputDir: '../public'"})
	assert.Empty(t, c.BuildEnv)
}

// fixed returns the variables of the build of a component of Node after each failure in turn, and the changes made.
func fixed(t *testing.T, files, env map[string]string, stage string, logs ...string) (map[string]string, int) {
	t.Helper()
	src := write(t, t.TempDir(), files)
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "javascript", BuildEnv: env}}}
	done := 0
	for _, log := range logs {
		f := &sandbox.Failure{Stage: stage, Component: "app", Log: log}
		if (Cascade{}).adjustNode(context.Background(), src, &rc, f) {
			done++
		}
	}
	return rc.Components[0].BuildEnv, done
}

// HU-EJE-02: what npm, yarn, pnpm, gyp and webpack say without a doubt is corrected without the agent, once.
func TestEJE02_AdjustsNode(t *testing.T) {
	build, pkg := sandbox.StageBuild, map[string]string{"package.json": "{}"}
	const peers = "npm ERR! code ERESOLVE"
	env, n := fixed(t, pkg, map[string]string{railpackNpmInstall: "npm install --before=2022-01-01"}, build, peers,
		peers)
	assert.Equal(t, "npm install --legacy-peer-deps --before=2022-01-01", env[railpackNpmInstall])
	assert.Equal(t, 1, n)

	const gone = "npm error code ETARGET"
	locked := map[string]string{"package.json": "{}", "package-lock.json": "<<<<<<<"}
	env, n = fixed(t, locked, nil, build, "npm ERR! code EJSONPARSE", peers, gone)
	assert.Equal(t, "sh -c 'rm -f package-lock.json npm-shrinkwrap.json && npm install --legacy-peer-deps'",
		env[railpackNpmInstall])
	assert.Equal(t, 2, n)
	env, _ = fixed(t, pkg, map[string]string{railpackNpmInstall: "npm install --before=2022-01-01"}, build, gone)
	assert.Equal(t, "npm install", env[railpackNpmInstall])

	env, n = fixed(t, pkg, nil, build, "Error: error:0308010C:digital envelope routines::unsupported",
		"ModuleNotFoundError: No module named 'distutils'\ngyp ERR! x", "gyp ERR! build error")
	assert.Equal(t, map[string]string{"NODE_OPTIONS": legacyOpenSSL, "RAILPACK_PACKAGES": "python@3.9"}, env)
	assert.Equal(t, 2, n)
	env, n = fixed(t, pkg, map[string]string{"RAILPACK_NODE_VERSION": "10"}, build, "gyp ERR! a", "gyp ERR! b")
	assert.Equal(t, "8", env["RAILPACK_NODE_VERSION"])
	assert.Equal(t, 1, n)

	env, _ = fixed(t, map[string]string{"package.json": "{}", "yarn.lock": ""}, nil, build,
		"error Your lockfile needs to be updated, but yarn was run with `--frozen-lockfile`.")
	assert.Equal(t, "yarn install", env[railpackInstallCmd])
	env, _ = fixed(t, map[string]string{"package.json": "{}", "pnpm-lock.yaml": ""}, nil, build,
		"ERR_PNPM_OUTDATED_LOCKFILE")
	assert.Equal(t, "pnpm install --no-frozen-lockfile", env[railpackInstallCmd])
}

// HU-EJE-02: code that is newer than the chosen Node gets the current one; a failure of the application itself is left
// to the agent.
func TestEJE02_GoesBackToTheCurrentNode(t *testing.T) {
	pkg := map[string]string{"package.json": "{}"}
	const newer = "x ||= 1\nSyntaxError: Unexpected token '||='"
	env, n := fixed(t, pkg, map[string]string{"RAILPACK_NODE_VERSION": "12"}, sandbox.StageStart, newer, newer)
	assert.Empty(t, env)
	assert.Equal(t, 1, n)
	_, n = fixed(t, pkg, nil, sandbox.StageStart, "TypeError: x is undefined", "npm ERR! code ERESOLVE")
	assert.Zero(t, n)
}

// HU-EJE-02: the packages that download a browser when they are installed leave it out (Gas-Agency-System).
func TestEJE02_BrowsersAreNotDownloaded(t *testing.T) {
	app := node(t, "express", time.Time{}, map[string]string{
		"package.json": `{"dependencies":{"puppeteer":"^24"},"devDependencies":{"cypress":"13"}}`})

	assert.Equal(t, "true", app.BuildEnv["PUPPETEER_SKIP_DOWNLOAD"])
	assert.Equal(t, "0", app.BuildEnv["CYPRESS_INSTALL_BINARY"])
	assert.NotContains(t, app.BuildEnv, "PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD")
}

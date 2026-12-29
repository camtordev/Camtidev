package cascade

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

var (
	// lostGem matches a version of a gem that is not published any more or that does not compile.
	lostGem = regexp.MustCompile(
		`Could not find ([a-z0-9][\w-]*)-\d[\w.]* in any of the sources|` +
			`Your bundle is locked to ([a-z0-9][\w-]*) \([\d.]+\)[^\n]*, but that version|` +
			"`gem install ([a-z0-9][\\w-]*) -v '[^']+'")
	// lostLogger is what the versions of Rails before 7.1 say with a newer concurrent-ruby, which does not load it.
	lostLogger = regexp.MustCompile(`uninitialized constant ActiveSupport::LoggerThreadSafeLevel::Logger`)
	// oldCode matches the errors of C that the compiler only warned about before.
	oldCode = regexp.MustCompile(`\[-Wincompatible-pointer-types\]|\[-Wimplicit-function-declaration\]|` +
		`\[-Wint-conversion\]|\[-Wimplicit-int\]`)
)

// noBinstubs matches a Webpacker without its programs in bin/, and webpackerBinstubs is the order that writes them.
var noBinstubs = regexp.MustCompile(`webpack binstubs not found`)

const webpackerBinstubs = "bundle exec rake webpacker:binstubs"

// lostRuby matches a program of a gem that does not find Ruby beside it.
var lostRuby = regexp.MustCompile(`exec: ` + gemPrograms + `/ruby: not found`)

// missingProgram matches a program that a gem runs and the image does not have, and programPackages the packages that
// bring the known ones.
var (
	missingProgram  = regexp.MustCompile(`No such file or directory - ([a-z][\w-]*)\b`)
	programPackages = map[string]string{"git": "git", "convert": "imagemagick", "identify": "imagemagick",
		"mogrify": "imagemagick", "ffmpeg": "ffmpeg", "pdftotext": "poppler-utils", "pdftoppm": "poppler-utils",
		"gs": "ghostscript", "file": "file", "zip": "zip", "unzip": "unzip", "curl": "curl",
		"psql": "postgresql-client"}
)

const rubyOptions = "RUBYOPT"

// maxGemUpdates is how many gems change their version before the agent takes over: each one costs a build.
const maxGemUpdates = 4

// adjustRuby corrects in a Ruby component what the failure says without a doubt, each thing once.
func (c Cascade) adjustRuby(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || rc.Components[i].Language != "ruby" || answered(*rc, f.Component) {
		return false
	}
	x := &rc.Components[i]
	done := fixRuby(x, f.Log)
	if done != "" {
		c.logger().InfoContext(ctx, "adjusting the build of Ruby", "component", x.Name, "change", done)
	}
	return done != ""
}

// fixRuby applies the first correction that the log asks for and is not there yet, and returns what it did.
func fixRuby(c *recipe.Component, log string) string {
	install := c.BuildEnv[railpackInstallCmd]
	if name := updateLostGem(c, log); name != "" {
		return "another version of " + name
	}
	if callsItself(c, log) && install != "" && useOldRuby(c) {
		return "the Ruby of its time"
	}
	if lostRuby.MatchString(log) && install != "" && !strings.Contains(install, gemRuby) {
		setVar(&c.BuildEnv, railpackInstallCmd, gemRuby+" && "+install)
		return "Ruby beside the programs of its gems"
	}
	if program := addProgram(c, log); program != "" {
		return "the program " + program
	}
	if oldCode.MatchString(log) && install == "" {
		setVar(&c.BuildEnv, railpackInstallCmd, permissive+" && bundle install && cp "+gemfileLock+" "+builtLock)
		return "a compiler that accepts old code"
	}
	if addBinstubs(c, log) {
		return "the programs of Webpacker, which the project leaves out of its repository"
	}
	if lostLogger.MatchString(log) && c.Env[rubyOptions] == "" {
		setVar(&c.Env, rubyOptions, "-rlogger")
		if build := c.BuildEnv[railpackBuildCmd]; build != "" {
			setVar(&c.BuildEnv, railpackBuildCmd, "export RUBYOPT=-rlogger && "+build)
		}
		return "the logger that Rails expects loaded"
	}
	return ""
}

// addBinstubs writes, once, the programs of Webpacker before the assets are compiled.
func addBinstubs(c *recipe.Component, log string) bool {
	const compile = "bundle exec rake assets:precompile"
	build := c.BuildEnv[railpackBuildCmd]
	if !noBinstubs.MatchString(log) || !strings.Contains(build, compile) || strings.Contains(build, webpackerBinstubs) {
		return false
	}
	setVar(&c.BuildEnv, railpackBuildCmd, strings.Replace(build, compile, webpackerBinstubs+" && "+compile, 1))
	return true
}

// updateLostGem changes the version of the gem that the log says that cannot be installed, once each, and returns it.
func updateLostGem(c *recipe.Component, log string) string {
	install := c.BuildEnv[railpackInstallCmd]
	m := lostGem.FindStringSubmatch(log)
	if m == nil || strings.Count(install, updateGem) >= maxGemUpdates {
		return ""
	}
	name := m[1] + m[2] + m[3]
	update := updateGem + name
	if !strings.Contains(install, "bundle install") || strings.Contains(install, update+" ") {
		return ""
	}
	setVar(&c.BuildEnv, railpackInstallCmd, strings.Replace(install, "bundle install", update+" && bundle install", 1))
	return name
}

// addProgram installs the first known program that the log misses and is not there yet, and returns it.
func addProgram(c *recipe.Component, log string) string {
	for _, m := range missingProgram.FindAllStringSubmatch(log, -1) {
		if name := programPackages[m[1]]; name != "" && installSystem(c, name) {
			return m[1]
		}
	}
	return ""
}

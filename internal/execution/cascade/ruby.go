package cascade

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	gemfile     = "Gemfile"
	gemfileLock = "Gemfile.lock"
	// builtLock is the lock file that the installation really used, in the only folder that reaches the image from it.
	builtLock = "/usr/local/bundle/" + gemfileLock
	useLock   = "cp " + builtLock + " " + gemfileLock
	// gemPrograms is the folder of the programs of the gems. The versions of Ruby before 2.6 do not bring Bundler, so
	// it is one of them.
	gemPrograms = "/usr/local/bundle/bin"
	// gemRuby puts Ruby beside the programs of the gems: the ones of a Ruby that can be moved look for it there.
	gemRuby = "mkdir -p " + gemPrograms + " && ln -sf $(mise which ruby) " + gemPrograms + "/ruby"
	gemPath = "export PATH=" + gemPrograms + ":$PATH && "
)

// rubyReleases are the versions of Ruby that the build can install, with their day, the oldest first.
var rubyReleases = []struct {
	version  version
	released string
}{
	{version{2, 5}, "2017-12-25"}, {version{2, 6}, "2018-12-25"}, {version{2, 7}, "2019-12-25"},
	{version{3, 0}, "2020-12-25"}, {version{3, 1}, "2021-12-25"}, {version{3, 2}, "2022-12-25"},
	{version{3, 3}, "2023-12-25"}, {version{3, 4}, "2024-12-25"},
}

// railsRuby is the last version of Ruby that each series of Rails runs with without changes.
var railsRuby = []struct{ rails, ruby version }{
	{version{5, 1}, version{2, 6}}, {version{6, 0}, version{2, 7}}, {version{6, 1}, version{3, 0}},
	{version{7, 0}, version{3, 2}}, {version{7, 1}, version{3, 3}},
}

var (
	// gemfileRuby matches the version of Ruby that a Gemfile asks for.
	gemfileRuby  = regexp.MustCompile(`(?m)^\s*ruby\s+['"]([^'"]+)['"]`)
	minorVersion = regexp.MustCompile(`(\d+)\.(\d+)`)
	lockRuby     = regexp.MustCompile(`(?m)^RUBY VERSION\s+ruby (\d+)\.(\d+)`)
	lockBundler  = regexp.MustCompile(`(?m)^BUNDLED WITH\s+(\d+\.\d+\.\d+)\s*$`)
	lockGem      = `(?m)^    %s \((\d+)\.(\d+)`
	gemfileGem   = `(?m)^\s*gem\s+['"]%s['"]\s*,\s*['"][^\d'"]*(\d+)(?:\.(\d+))?`
	// lockLinux matches a lock file with the gems of this system, or with the ones that any system compiles.
	lockLinux = regexp.MustCompile(`(?m)^PLATFORMS\n(?:  \S+\n)*  (?:ruby|x86_64-linux(?:-gnu)?)\n`)
)

// lastOldC is the last Ruby whose gems were written when a compiler of C only warned about what now is an error.
var lastOldC = version{3, 3}

// configureRuby gives the Ruby components the version of Ruby of their time, the Bundler of their lock file and what
// their gems need to be compiled today, and applies the migrations of Rails before it starts.
func configureRuby(rc *recipe.Recipe, in Input) {
	for i := range rc.Components {
		c := &rc.Components[i]
		dir := filepath.Join(in.Target.SrcDir, filepath.FromSlash(c.Path))
		gems := readFile(dir, gemfile)
		if c.Language != "ruby" || gems == "" || fileExists(filepath.Join(dir, "railpack.json")) {
			continue
		}
		lock := readFile(dir, gemfileLock)
		v, own := rubyOf(dir, gems, lock, in.CommitDate)
		if v.major > 0 && !own {
			setVar(&c.BuildEnv, runtimeVars["ruby"], v.String())
		}
		addGemLibraries(c, gems+lock)
		if v.major > 0 && v.compare(lastOldC) <= 0 || changesLock(lock) || buildDatabase(dir, gems) != "" {
			setVar(&c.BuildEnv, railpackInstallCmd, installGems(lock, bundlerOf(v, gems, lock)))
			setVar(&c.BuildEnv, railpackBuildCmd, buildRails(dir, gems+lock))
			setVar(&c.Env, "PATH", gemPrograms+":"+imagePath)
		}
		if v := gemVersion("rails", gems, lock); v.major > 0 {
			startRails(c, dir, v)
		}
		if old := gemVersion("rails", gems, lock); needsOldRuby(v, old) {
			useOldRuby(c)
			olderDatabase(rc)
		}
	}
}

// rubyOf returns the version of Ruby for the project of dir, and whether the project itself says it in a file that the
// build reads. It is the zero one when nothing says it.
func rubyOf(dir, gems, lock string, commit time.Time) (version, bool) {
	if m := minorVersion.FindStringSubmatch(readFile(dir, ".ruby-version")); m != nil {
		return version{number(m[1]), number(m[2])}, true
	}
	if m := gemfileRuby.FindStringSubmatch(gems); m != nil {
		if strings.ContainsAny(m[1], "~<>") {
			return rubyWithin(strings.ReplaceAll(m[1], "~>", "~"), commit), false
		}
		if n := minorVersion.FindStringSubmatch(m[1]); n != nil {
			return version{number(n[1]), number(n[2])}, true
		}
	}
	if m := lockRuby.FindStringSubmatch(lock); m != nil {
		return version{number(m[1]), number(m[2])}, true
	}
	return rubyOfRails(rubyWithin("*", commit), gemVersion("rails", gems, lock)), false
}

// rubyOfRails returns v, or the last version of Ruby that a series of Rails runs with when that one is older.
func rubyOfRails(v, rails version) version {
	for _, r := range railsRuby {
		if rails.major == 0 || rails.compare(r.rails) > 0 {
			continue
		}
		if v.major == 0 || v.compare(r.ruby) > 0 {
			return r.ruby
		}
		return v
	}
	return v
}

// rubyWithin returns the last version of Ruby that had been out for a year on that date and that a constraint of a
// Gemfile allows, or the first allowed one. Without a date only a constraint chooses.
func rubyWithin(constraint string, commit time.Time) version {
	var v version
	if commit.IsZero() && constraint == "*" {
		return v
	}
	for _, r := range rubyReleases {
		if !r.version.satisfiesAll(constraint) {
			continue
		}
		released, err := time.Parse(time.DateOnly, r.released)
		if err != nil || v.major > 0 && !commit.IsZero() && released.AddDate(1, 0, 0).After(commit) {
			break
		}
		v = r.version
	}
	return v
}

// gemVersion returns the series of a gem: the locked one, else the one that the Gemfile asks for.
func gemVersion(name, gems, lock string) version {
	for pattern, text := range map[string]string{lockGem: lock, gemfileGem: gems} {
		if m := regexp.MustCompile(strings.Replace(pattern, "%s", name, 1)).FindStringSubmatch(text); m != nil {
			return version{number(m[1]), number(m[2])}
		}
	}
	return version{}
}

// lostGems match in a lock file the versions of the gems that cannot be installed any more: the ones of mimemagic that
// its author took out, and the ones of puma that need an OpenSSL that no version of Ruby is built with here.
var lostGems = []struct {
	name   string
	locked *regexp.Regexp
}{
	{"mimemagic", regexp.MustCompile(`(?m)^    mimemagic \((?:0\.[12]\.|0\.3\.[0-9]\))`)},
	{"puma", regexp.MustCompile(`(?m)^    puma \((?:2\.|3\.[0-6]\.)`)},
}

// updateGems returns the commands that change in the lock file the gems that cannot be installed, and only them, by a
// version that the Gemfile also allows.
func updateGems(lock string) []string {
	var steps []string
	for _, g := range lostGems {
		if g.locked.MatchString(lock) {
			steps = append(steps, updateGem+g.name)
		}
	}
	return steps
}

const updateGem = "bundle lock --conservative --update "

// changesLock reports whether the lock file has to change to be installed here.
func changesLock(lock string) bool {
	return len(updateGems(lock)) > 0 || lock != "" && !lockLinux.MatchString(lock)
}

// permissive makes the compiler warn about the old code of C that it now refuses. The configuration of Ruby decides the
// options of its gems and no variable adds one to all of them, so the compiler of the build is a script that does it.
const permissive = `for p in gcc g++; do printf "%s\n" "#!/bin/sh" "exec /usr/bin/$p -fpermissive \"\$@\"" ` +
	`> /usr/local/bin/$p && chmod +x /usr/local/bin/$p; done`

// firstWithBundler is the first Ruby that brings Bundler, and the others are the last versions of Bundler for the older
// ones: Rails 4 refuses the second.
var firstWithBundler = version{2, 6}

const (
	bundlerOfRails4 = "1.17.3"
	bundlerOfRuby2  = "2.3.27"
)

// bundlerOf returns the version of Bundler to install: the one that made the lock file or, when it does not say it, one
// for a Ruby that brings none. It is "" to use the one of Ruby.
func bundlerOf(ruby version, gems, lock string) string {
	if m := lockBundler.FindStringSubmatch(lock); m != nil {
		return m[1]
	}
	switch rails := gemVersion("rails", gems, lock); {
	case ruby.major == 0 || ruby.compare(firstWithBundler) >= 0:
		return ""
	case rails.major > 0 && rails.major < 5:
		return bundlerOfRails4
	}
	return bundlerOfRuby2
}

// installGems returns the command that installs the gems with a version of Bundler, or with the one of Ruby.
func installGems(lock, bundler string) string {
	steps := []string{gemPath + permissive}
	if bundler != "" {
		steps = append(steps, "gem install -N bundler:"+bundler)
	}
	if lock != "" && !lockLinux.MatchString(lock) {
		steps = append(steps, "bundle lock --add-platform x86_64-linux")
	}
	steps = append(steps, updateGems(lock)...)
	return strings.Join(append(steps, "bundle install", "cp "+gemfileLock+" "+builtLock), " && ")
}

// buildRails returns the command that builds the project of dir after installGems: the lock file that it used and, in a
// project of Rails with styles and scripts to compile, its assets.
func buildRails(dir, gems string) string {
	command := gemPath + useLock
	if strings.Contains(readFile(dir, filepath.Join("config", "application.rb")), "Rails::Application") &&
		(strings.Contains(gems, "sprockets") || strings.Contains(gems, "propshaft")) {
		if usesWebpacker(dir) {
			command += " && " + noYarnCheck + " && yarn install --frozen-lockfile --ignore-engines"
		}
		command += " && " + buildDatabase(dir, gems) + "bundle exec rake assets:precompile"
	}
	if install := viteInstall(dir, gems); install != "" {
		command += " && " + install + " && " + buildDatabase(dir, gems) + "bundle exec vite build --mode=development"
	}
	return command
}

// buildDatabase returns the variable that lets Rails load its environment in the build of a project without
// config/database.yml, which takes its address from DATABASE_URL alone, or "". Nothing connects to it: the real address
// is only there when the system starts.
func buildDatabase(dir, gems string) string {
	if fileExists(filepath.Join(dir, "config", "database.yml")) {
		return ""
	}
	for gem, scheme := range map[string]string{"pg": "postgresql", "mysql2": "mysql2"} {
		if regexp.MustCompile(`(?m)^\s*gem ['"]` + gem + `['"]`).MatchString(gems) {
			return "DATABASE_URL=" + scheme + "://localhost/build "
		}
	}
	return ""
}

// viteInstall returns the command that installs the packages, also the ones for development, of a Rails project that
// compiles its scripts with Vite, or "". Its server compiles them when a page asks, and there the packages are missing.
func viteInstall(dir, gems string) string {
	switch {
	case !strings.Contains(gems, "vite_rails") && !strings.Contains(gems, "vite_ruby"):
		return ""
	case fileExists(filepath.Join(dir, "yarn.lock")):
		return "yarn install --frozen-lockfile --ignore-engines --production=false"
	case fileExists(filepath.Join(dir, npmLock)):
		return "npm ci --include=dev"
	}
	return ""
}

// noYarnCheck turns off the check of Webpacker that stops Rails when the packages of Node are not in the folder where
// Yarn installed them; the build moves them. It changes the copy inside the image, never the project.
const noYarnCheck = `sed -i "s/check_yarn_integrity:.*/check_yarn_integrity: false/" ` + webpackerConfig

const webpackerConfig = "config/webpacker.yml"

// usesWebpacker reports whether the project of dir compiles its scripts with Webpacker and the packages of Yarn. The
// step of Railpack that compiles them does not have those packages.
func usesWebpacker(dir string) bool {
	return fileExists(filepath.Join(dir, filepath.FromSlash(webpackerConfig))) &&
		fileExists(filepath.Join(dir, "yarn.lock"))
}

// startRails applies the migrations before the server: in development, every page of Rails is an error until then.
func startRails(c *recipe.Component, dir string, rails version) {
	if found, _ := filepath.Glob(filepath.Join(dir, "db", "migrate", "*.rb")); len(found) == 0 {
		return
	}
	command := "rm -f tmp/pids/server.pid; bundle exec rake db:migrate"
	if rails.major >= 6 {
		command = "rm -f tmp/pids/server.pid; bundle exec rake db:prepare"
	}
	if usesWebpacker(dir) {
		command = noYarnCheck + "; " + command
	}
	if c.BuildEnv[railpackInstallCmd] != "" {
		command = useLock + "; " + command // the files of the scripts of Node bring the first one back
	}
	server := "rails"
	if fileExists(filepath.Join(dir, "bin", "rails")) {
		server = "ruby bin/rails" // it may lack the permission to run, or have the line ends of Windows
	}
	setVar(&c.BuildEnv, railpackStartCmd,
		command+"; bundle exec "+server+" server -b 0.0.0.0 -p ${PORT:-3000}")
}

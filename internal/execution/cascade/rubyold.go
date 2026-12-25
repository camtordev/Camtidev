package cascade

import (
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// oldRuby is the version of the official image for the projects that run with none of rubyReleases.
var oldRuby = version{2, 3}

// firstRailsOfRuby24 is the first series of Rails with a release that runs with Ruby 2.4, which made one class of the
// two of the integers: in the ones before, every page calls itself until it fails.
var firstRailsOfRuby24 = version{4, 2}

// lostIntegers is that failure, by the place where it happens. Rails 4.2 has it too until its version 4.2.8.
// endlessCalls is what Ruby says of it, and of any other method that calls itself for ever.
var (
	lostIntegers = regexp.MustCompile(`active_support/core_ext/numeric/conversions\.rb:\d+:in .block \(2 levels\)`)
	endlessCalls = regexp.MustCompile(`stack level too deep`)
	railsInLog   = regexp.MustCompile(`\b(?:activesupport|actionpack|activerecord|railties)-(\d+)\.\d`)
)

// lastWithOldRails is the last Ruby that the cascade gives to the series of Rails with that failure.
var lastWithOldRails = version{2, 6}

// callsItself reports whether the log is the failure of the integers. Without its place, the version of Rails in the
// log decides or, when it says none, the Ruby that the project of its time got: a newer one runs with nothing older.
func callsItself(c *recipe.Component, log string) bool {
	if lostIntegers.MatchString(log) {
		return true
	}
	if !endlessCalls.MatchString(log) {
		return false
	}
	if m := railsInLog.FindStringSubmatch(log); m != nil {
		return number(m[1]) < firstRailsOfRuby24.major+1
	}
	m := minorVersion.FindStringSubmatch(c.BuildEnv[runtimeVars["ruby"]])
	return m != nil && version{number(m[1]), number(m[2])}.compare(lastWithOldRails) <= 0
}

func needsOldRuby(ruby, rails version) bool {
	return ruby.major > 0 && ruby.compare(oldRuby) <= 0 ||
		rails.major > 0 && rails.compare(firstRailsOfRuby24) < 0
}

// withoutRubyLine leaves out of the Gemfile of the image the exact version of Ruby, which Bundler would refuse.
const withoutRubyLine = `sed -i "/^ *ruby [^a-z]/d" ` + gemfile

// useOldRuby runs c on the image of the old Ruby, and reports whether it was not there yet. Railpack still plans with
// the first version that it knows.
func useOldRuby(c *recipe.Component) bool {
	if c.BuildEnv[sandbox.RubyImage] != "" {
		return false
	}
	setVar(&c.BuildEnv, sandbox.RubyImage, oldRuby.String())
	setVar(&c.BuildEnv, runtimeVars["ruby"], rubyReleases[0].version.String())
	for _, name := range []string{railpackInstallCmd, railpackBuildCmd} {
		if command := c.BuildEnv[name]; command != "" {
			setVar(&c.BuildEnv, name, withoutRubyLine+" && "+strings.TrimPrefix(command, withoutRubyLine+" && "))
		}
	}
	return true
}

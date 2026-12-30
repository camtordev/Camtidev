package cascade

import (
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// lostClasses matches a module that does not find the classes of another one.
var lostClasses = regexp.MustCompile(`COMPILATION ERROR[\s\S]*package [\w.]+ does not exist`)

// plainJars leaves the classes of each module where the others look for them.
const plainJars = " -Dspring-boot.repackage.skip=true"

// fixJavaBuild applies, once, the correction that the log of a build asks for, and returns what it did.
func fixJavaBuild(c *recipe.Component, log string) string {
	build := c.BuildEnv[railpackBuildCmd]
	if lostClasses.MatchString(log) && !strings.Contains(build, plainJars) {
		return packageApart(c, build)
	}
	return ""
}

// webJar matches the module whose jar is started, in the build of a project of several.
var webJar = regexp.MustCompile(` && mkdir -p target && cp ([\w./-]+)/target/\*\.jar target/$`)

// packageApart builds the modules of a project first as plain libraries, and then only the one that starts as an
// application. The plugin of Spring Boot puts all the classes of a jar in a folder of its own, so a module that others
// use and that has the plugin too stops them; in the editor of the author, which never makes that jar, it works.
func packageApart(c *recipe.Component, build string) string {
	m := webJar.FindStringSubmatchIndex(build)
	if m == nil {
		return ""
	}
	command, module := build[:m[0]], build[m[2]:m[3]]
	program, _, ok := strings.Cut(command, mavenBuild)
	if !ok {
		return ""
	}
	setVar(&c.BuildEnv, railpackBuildCmd, command+plainJars+" && "+program+" -B -DskipTests -f "+module+
		"/pom.xml package"+build[m[0]:])
	return "the modules as libraries and only the one that starts as an application"
}

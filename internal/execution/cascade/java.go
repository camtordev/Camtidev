package cascade

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// pomJava match the version of Java that a pom.xml declares, as "1.8", "8" or "17", the surest first.
var pomJava = []*regexp.Regexp{
	regexp.MustCompile(`<java\.version>\s*(?:1\.)?(\d+)[\d._]*\s*<`),
	regexp.MustCompile(`<maven\.compiler\.(?:release|source|target)>\s*(?:1\.)?(\d+)\s*<`),
	regexp.MustCompile(`<(?:release|source|target)>\s*(?:1\.)?(\d+)\s*</(?:release|source|target)>`),
}

var (
	// pomCompiler matches the compiler of the computer of the author, which no other one has.
	pomCompiler = regexp.MustCompile(`<executable>\s*[A-Za-z]:\\[^<]*javac[^<]*</executable>`)
	// pomBoot matches the version of the Spring Boot that a pom.xml has as its parent.
	pomBoot = regexp.MustCompile(`<artifactId>spring-boot-starter-parent</artifactId>\s*<version>\s*(\d+)\.`)
	// pomWar matches a pom.xml whose result is a .war, and pomBootPlugin the plugin that lets it start alone.
	pomWar        = regexp.MustCompile(`<packaging>\s*war\s*</packaging>`)
	pomBootPlugin = regexp.MustCompile(`<artifactId>\s*spring-boot-maven-plugin\s*</artifactId>`)
)

const (
	// withoutCompiler builds with the compiler of the image. No option of Maven wins over the path written in pom.xml,
	// so the line is removed from the copy inside the image: the project is never touched. Railpack drops the quotes of
	// a command, so it has none.
	withoutCompiler = `sed -i /executable.*javac/d pom.xml && `
	mavenBuild      = " -B -DskipTests clean install"
	// productionProfile is the option that Railpack also gives; a project without that profile ignores it.
	productionProfile = " -Pproduction"
	skipTestCompile   = "-Dmaven.test.skip=true"
	// javaHome is the real folder of Java. The wrappers look for it from the program in the path, which here is a link
	// to the manager of tools, and stop at a folder that is not one of Java.
	javaHome = "env JAVA_HOME=$(mise where java) "
	runWar   = "java $JAVA_OPTS -Dserver.port=$PORT -jar target/*.war"
)

// usualMaven is the series of Maven that the projects of these years were built with. The next one refuses what it only
// warned about, as a dependency written twice (vet-clinic-management-system).
const usualMaven = "maven@3.9"

// refusedPom matches a pom.xml that Maven does not accept, before it builds anything.
var refusedPom = regexp.MustCompile(`problems were encountered while processing the POMs`)

// javaReleases are the versions of Java that the build can install, the oldest first.
var javaReleases = []int{8, 11, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25}

// installableJava returns the version of Java that builds a project written for v: itself, or the next one there is.
func installableJava(v int) string {
	for _, r := range javaReleases {
		if r >= v {
			return strconv.Itoa(r)
		}
	}
	return strconv.Itoa(v)
}

// configureJava builds the Java components with the version that their project declares, and with the wrapper of their
// tool only when it works here: Railpack uses its own version, and the annotation processors of an older project stop
// with it.
func configureJava(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if c.Language != "java" {
			continue
		}
		dir := filepath.Join(src, filepath.FromSlash(c.Path))
		if pom, err := os.ReadFile(filepath.Join(dir, "pom.xml")); err == nil {
			configureMaven(c, dir, string(pom))
			continue
		}
		configureGradle(c, dir)
	}
}

func configureMaven(c *recipe.Component, dir, pom string) {
	if v := javaOfPom(pom); v > 0 {
		setVar(&c.BuildEnv, runtimeVars["java"], installableJava(v))
	}
	command := maven(dir) + mavenBuild
	switch {
	case pomCompiler.MatchString(pom):
		setVar(&c.BuildEnv, railpackBuildCmd, withoutCompiler+command)
	case fileExists(filepath.Join(dir, "mvnw")):
		setVar(&c.BuildEnv, railpackBuildCmd, command+productionProfile)
	}
	if module := webModule(dir, pom); module != "" {
		// Railpack takes to the image the folder target of the root, and starts the jar in it.
		build := cmp.Or(c.BuildEnv[railpackBuildCmd], "mvn"+mavenBuild)
		setVar(&c.BuildEnv, railpackBuildCmd, build+" && mkdir -p target && cp "+module+"/target/*.jar target/")
		setVar(&c.BuildEnv, railpackStartCmd, runModule)
		return
	}
	if pomWar.MatchString(pom) && pomBootPlugin.MatchString(pom) {
		setVar(&c.BuildEnv, railpackStartCmd, runWar)
	}
}

// javaOfPom returns the version of Java of a pom.xml: the one it declares, else the one that its Spring Boot supposes.
// It is 0 when nothing says it.
func javaOfPom(pom string) int {
	for _, p := range pomJava {
		if m := p.FindStringSubmatch(pom); m != nil {
			return number(m[1])
		}
	}
	if m := pomBoot.FindStringSubmatch(pom); m != nil {
		return javaOfBoot(number(m[1]))
	}
	return 0
}

// javaOfBoot returns the version of Java that a major version of Spring Boot supposes.
func javaOfBoot(major int) int {
	if major >= 3 {
		return 17
	}
	return 8
}

// maven returns the wrapper of the project at dir, when it has one that works here, or the Maven of the image.
func maven(dir string) string {
	settings := readFile(dir, filepath.Join(".mvn", "wrapper", "maven-wrapper.properties"))
	if settings == "" || strings.Contains(settings, "=http://") || !unixScript(dir, "mvnw") {
		return "mvn"
	}
	if strings.Contains(readFile(dir, "mvnw"), "${0%/*}") {
		return javaHome + "sh ./mvnw" // the newer one takes its folder from the path that it is called with
	}
	return javaHome + "sh mvnw"
}

// ownMaven matches the call of the wrapper in a command.
var ownMaven = regexp.MustCompile(regexp.QuoteMeta(javaHome) + `sh (?:\./)?mvnw`)

// unixScript reports whether dir has that script with the line ends that a Unix shell reads.
func unixScript(dir, name string) bool {
	text := readFile(dir, name)
	return text != "" && !strings.Contains(text, "\r\n")
}

// testCompile matches a build of Maven that stops because its tests do not compile; they are not needed here.
var testCompile = regexp.MustCompile(`(?:maven-compiler-plugin|compiler):[\d.]*:?testCompile`)

// lostWrapper matches a wrapper of Maven that cannot download the Maven that it wants.
var lostWrapper = regexp.MustCompile(`(?:wget|curl): Failed to fetch \S*maven`)

// adjustJava builds, each thing once, with the Maven of the image when the wrapper of the project does not get its own,
// and without the tests when they do not compile.
func (c Cascade) adjustJava(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || rc.Components[i].Language != "java" || f.Stage != sandbox.StageBuild {
		return false
	}
	x := &rc.Components[i]
	command := x.BuildEnv[railpackBuildCmd]
	if wrapper := ownMaven.FindString(command); wrapper != "" && lostWrapper.MatchString(f.Log) {
		c.logger().InfoContext(ctx, "building with the Maven of the image", "component", x.Name)
		setVar(&x.BuildEnv, railpackBuildCmd, strings.Replace(command, wrapper, "mvn", 1))
		return true
	}
	if refusedPom.MatchString(f.Log) && x.BuildEnv[railpackPackages] == "" {
		c.logger().InfoContext(ctx, "building with the usual Maven", "component", x.Name, "tool", usualMaven)
		setVar(&x.BuildEnv, railpackPackages, usualMaven)
		return true
	}
	if done := fixJavaBuild(x, f.Log); done != "" {
		c.logger().InfoContext(ctx, "adjusting the build of Java", "component", x.Name, "change", done)
		return true
	}
	if !testCompile.MatchString(f.Log) {
		return false
	}
	if command == "" {
		command = "mvn" + mavenBuild
	}
	if strings.Contains(command, skipTestCompile) {
		return false
	}
	c.logger().InfoContext(ctx, "building without the tests, which do not compile", "component", x.Name)
	setVar(&x.BuildEnv, railpackBuildCmd, strings.Replace(command, "-DskipTests", skipTestCompile, 1))
	return true
}

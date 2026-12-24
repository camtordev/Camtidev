package cascade

import (
	"path/filepath"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

var (
	// gradleJava match the version of Java that a build of Gradle declares, the surest first.
	gradleJava = []*regexp.Regexp{
		regexp.MustCompile(`JavaLanguageVersion\.of\(\s*['"]?(\d+)`),
		regexp.MustCompile(`(?:source|target)Compatibility\s*=?\s*(?:JavaVersion\.VERSION_)?['"]?(?:1[._])?(\d+)`),
		regexp.MustCompile(`jvmTarget\s*=\s*(?:JvmTarget\.JVM_)?['"]?(?:1[._])?(\d+)`),
	}
	gradleBoot = regexp.MustCompile(
		`org\.springframework\.boot['"]\)?\s*version\s*['"](\d+)|spring-boot-gradle-plugin:(\d+)|` +
			`springBootVersion\s*=\s*['"](\d+)`)
	// gradleVersion matches the version of Gradle that the wrapper of a project downloads.
	gradleVersion = regexp.MustCompile(`gradle-(\d+)(?:\.\d+)*-`)
)

const (
	gradleBuild = " clean build -x check -x test"
	// runJar starts the only jar with everything inside, of the project itself or of one of its modules. Railpack looks
	// only in the modules.
	runJar = "java $JAVA_OPTS -Dserver.port=$PORT -jar " +
		"$(ls -1 build/libs/*.jar */build/libs/*.jar 2>/dev/null | grep -v plain | head -n 1)"
)

// configureGradle does for Gradle what configureMaven does for Maven, and also chooses a Java that the version of
// Gradle of the project runs with.
func configureGradle(c *recipe.Component, dir string) {
	build := readFile(dir, "build.gradle") + readFile(dir, "build.gradle.kts")
	wrapper := filepath.Join("gradle", "wrapper", "gradle-wrapper")
	if build == "" || !fileExists(filepath.Join(dir, "gradlew")) {
		return // Railpack does not know a project of Gradle without its wrapper
	}
	major := 0
	if m := gradleVersion.FindStringSubmatch(readFile(dir, wrapper+".properties")); m != nil {
		major = number(m[1])
	}
	if v := javaOfGradle(build, major); v > 0 {
		setVar(&c.BuildEnv, runtimeVars["java"], installableJava(v))
	}
	program := javaHome + "sh gradlew"
	if !fileExists(filepath.Join(dir, wrapper+".jar")) || !unixScript(dir, "gradlew") {
		program = "gradle" // the wrapper is not complete, as when a .gitignore leaves every .jar out
	}
	setVar(&c.BuildEnv, railpackBuildCmd, program+gradleBuild+productionProfile)
	setVar(&c.BuildEnv, railpackStartCmd, runJar)
}

// javaOfGradle returns the version of Java for a build file and a major version of Gradle, or 0 when nothing says it.
func javaOfGradle(build string, major int) int {
	for _, p := range gradleJava {
		if m := p.FindStringSubmatch(build); m != nil {
			return number(m[1])
		}
	}
	if m := gradleBoot.FindStringSubmatch(build); m != nil {
		return javaOfBoot(number(m[1] + m[2] + m[3]))
	}
	switch {
	case major > 0 && major < 7:
		return 8
	case major == 7:
		return 17
	}
	return 0
}

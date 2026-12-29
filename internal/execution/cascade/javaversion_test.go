package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// javaEnv returns the variables of the build of a Java component with those files.
func javaEnv(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	rc := recipe.Recipe{Components: []recipe.Component{{Path: ".", Language: "java"}}}
	configureJava(&rc, write(t, t.TempDir(), files))
	return rc.Components[0].BuildEnv
}

// HU-EJE-02: the version of Java comes from what the project declares, in any of its forms, else from its Spring Boot,
// and is one that the build can install.
func TestEJE02_JavaVersions(t *testing.T) {
	for name, c := range map[string]struct{ pom, want string }{
		"too old":         {"<java.version>1.7</java.version>", "8"},
		"not installable": {"<java.version>14</java.version>", "16"},
		"target":          {"<maven.compiler.target>11</maven.compiler.target>", "11"},
		"plugin":          {"<configuration><source>1.8</source><target>1.8</target></configuration>", "8"},
		"spring boot 2": {"<artifactId>spring-boot-starter-parent</artifactId>\n<version>2.1.8.RELEASE</version>",
			"8"},
		"spring boot 3": {"<artifactId>spring-boot-starter-parent</artifactId><version>3.1.0</version>", "17"},
		"variable":      {"<source>${x}</source>", ""},
	} {
		assert.Equal(t, c.want, javaEnv(t, map[string]string{"pom.xml": c.pom})["RAILPACK_JDK_VERSION"], name)
	}
	for name, c := range map[string]struct{ build, gradle, want string }{
		"compatibility": {"sourceCompatibility = '1.8'", "7.4", "8"},
		"constant":      {"sourceCompatibility = JavaVersion.VERSION_11", "7.4", "11"},
		"toolchain":     {"languageVersion = JavaLanguageVersion.of(17)", "8.5", "17"},
		"spring boot":   {"id 'org.springframework.boot' version '2.5.0'", "6.8", "8"},
		"gradle 6":      {"apply plugin: 'java'", "6.8.3", "8"},
		"gradle 7":      {"apply plugin: 'java'", "7.4", "17"},
		"unknown":       {"apply plugin: 'java'", "8.10", ""},
	} {
		env := javaEnv(t, map[string]string{"build.gradle": c.build, "gradlew": "#!/bin/sh\n",
			"gradle/wrapper/gradle-wrapper.properties": "distributionUrl=https\\://x/gradle-" + c.gradle + "-bin.zip"})
		assert.Equal(t, c.want, env["RAILPACK_JDK_VERSION"], name)
	}
}

// HU-EJE-02: the wrapper of the project runs with the real folder of Java, and the tool of the image replaces the one
// that cannot run here. A project of Spring Boot that is a .war starts from it.
func TestEJE02_JavaWrappers(t *testing.T) {
	const settings = ".mvn/wrapper/maven-wrapper.properties"
	wrapped := map[string]string{"pom.xml": "<project/>", "mvnw": "#!/bin/sh\n", settings: "distributionUrl=https://x"}
	const arguments = " -B -DskipTests clean install -Pproduction"
	assert.Equal(t, "env JAVA_HOME=$(mise where java) sh mvnw"+arguments, javaEnv(t, wrapped)[railpackBuildCmd])
	wrapped["mvnw"] = "#!/bin/sh\r\n"
	assert.Equal(t, "mvn"+arguments, javaEnv(t, wrapped)[railpackBuildCmd])
	wrapped["mvnw"], wrapped[settings] = "#!/bin/sh\n", "distributionUrl=http://repo1.maven.org/x"
	assert.Equal(t, "mvn"+arguments, javaEnv(t, wrapped)[railpackBuildCmd])

	gradle := map[string]string{"build.gradle.kts": "x", "gradlew": "#!/bin/sh\n",
		"gradle/wrapper/gradle-wrapper.jar": ""}
	const build = " clean build -x check -x test -Pproduction"
	env := javaEnv(t, gradle)
	assert.Equal(t, "env JAVA_HOME=$(mise where java) sh gradlew"+build, env[railpackBuildCmd])
	assert.Equal(t, runJar, env[railpackStartCmd])
	delete(gradle, "gradle/wrapper/gradle-wrapper.jar")
	assert.Equal(t, "gradle"+build, javaEnv(t, gradle)[railpackBuildCmd])
	assert.Empty(t, javaEnv(t, map[string]string{"build.gradle": "x"}))

	const war = "<packaging>war</packaging><artifactId>spring-boot-maven-plugin</artifactId>"
	assert.Equal(t, runWar, javaEnv(t, map[string]string{"pom.xml": war})[railpackStartCmd])
	assert.Empty(t, javaEnv(t, map[string]string{"pom.xml": "<packaging>war</packaging>"}))
}

// HU-EJE-02: the tests of a Java project that do not compile are left out of the build, once.
func TestEJE02_LeavesBrokenJavaTests(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "java"}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: "Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.8.1:testCompile (default)"}
	assert.True(t, (Cascade{}).adjust(context.Background(), &rc, f))
	assert.Equal(t, "mvn -B -Dmaven.test.skip=true clean install", rc.Components[0].BuildEnv[railpackBuildCmd])
	assert.False(t, (Cascade{}).adjust(context.Background(), &rc, f))
}

// HU-EJE-02: the wrapper that takes its folder from its own path is called with one (E-Commerce).
func TestEJE02_MavenWrapperThatNeedsItsPath(t *testing.T) {
	env := javaEnv(t, map[string]string{"pom.xml": "<project/>", "mvnw": "#!/bin/sh\ndone <\"${0%/*}/.mvn/x\"\n",
		".mvn/wrapper/maven-wrapper.properties": "distributionUrl=https://x"})

	assert.Contains(t, env[railpackBuildCmd], "env JAVA_HOME=$(mise where java) sh ./mvnw ")
}

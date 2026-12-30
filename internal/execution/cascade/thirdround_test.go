package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func TestEJE02_PackageThatNobodyDeclares(t *testing.T) {
	c := recipe.Component{}
	pkg := nodePackage{Dependencies: map[string]string{"express": "4"}}
	assert.True(t, installForgotten(&c, pkg, "Error: Cannot find module 'bcryptjs'"))
	assert.Equal(t, installAlso+"bcryptjs", c.BuildEnv[railpackBuildCmd])
	assert.False(t, installForgotten(&c, pkg, "Error: Cannot find module 'bcryptjs'"), "only once")
	assert.True(t, installForgotten(&c, pkg, "Error: Cannot find module '@scope/x/y'"))
	assert.Equal(t, installAlso+"@scope/x bcryptjs", c.BuildEnv[railpackBuildCmd])
	for _, other := range []string{"./config.json", "@/lib/db", "express"} {
		assert.False(t, installForgotten(&c, pkg, "Cannot find module '"+other+"'"), other)
	}
}

func TestEJE02_ModulesThatUseEachOther(t *testing.T) {
	c := recipe.Component{BuildEnv: map[string]string{
		railpackBuildCmd: "mvn" + mavenBuild + " && mkdir -p target && cp Admin/target/*.jar target/"}}
	const log = "[ERROR] COMPILATION ERROR : \n[ERROR] A.java:[15,23] package com.library.dto does not exist"
	assert.NotEmpty(t, fixJavaBuild(&c, log))
	assert.Equal(t, "mvn"+mavenBuild+plainJars+" && mvn -B -DskipTests -f Admin/pom.xml package"+
		" && mkdir -p target && cp Admin/target/*.jar target/", c.BuildEnv[railpackBuildCmd])
	assert.Empty(t, fixJavaBuild(&c, log), "only once")
}

func TestEJE02_PluginsBeforeGradle9(t *testing.T) {
	c := recipe.Component{BuildEnv: map[string]string{
		railpackBuildCmd: javaHome + "sh gradlew" + gradleBuild + " -P x"}}
	const log = "> Cannot mutate the dependency attributes of configuration ':runtimeOnly' after"
	assert.NotEmpty(t, fixJavaBuild(&c, log))
	assert.Equal(t, "gradle"+gradleBuild+" -P x", c.BuildEnv[railpackBuildCmd])
	assert.Equal(t, usualGradle, c.BuildEnv[usualGradleVar])
	assert.Empty(t, fixJavaBuild(&c, log), "only once")
}

func TestEJE02_FolderThatGitDoesNotKeep(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", BuildEnv: map[string]string{
		railpackBuildCmd: "x"}}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: `ERROR: failed to calculate checksum of ref a::b: "/app/lib": not found`}
	assert.True(t, Cascade{}.makeFolder(t.Context(), &rc, f))
	assert.Equal(t, "mkdir -p lib && x", rc.Components[0].BuildEnv[railpackBuildCmd])
	assert.False(t, Cascade{}.makeFolder(t.Context(), &rc, f), "only once")
}

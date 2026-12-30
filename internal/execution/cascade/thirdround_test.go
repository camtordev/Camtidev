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

func TestEJE02_FolderThatGitDoesNotKeep(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", BuildEnv: map[string]string{
		railpackBuildCmd: "x"}}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app",
		Log: `ERROR: failed to calculate checksum of ref a::b: "/app/lib": not found`}
	assert.True(t, Cascade{}.makeFolder(t.Context(), &rc, f))
	assert.Equal(t, "mkdir -p lib && x", rc.Components[0].BuildEnv[railpackBuildCmd])
	assert.False(t, Cascade{}.makeFolder(t.Context(), &rc, f), "only once")
}

func TestEJE02_ApplicationUnderAPath(t *testing.T) {
	src := files(t, map[string]string{
		"src/main/resources/application.properties": "server.port=80\nserver.servlet.context-path=/admin\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "java"}}}
	openUnderPath(&rc, src)
	assert.Equal(t, "/admin", rc.Health.Path)

	src = files(t, map[string]string{
		"src/main/resources/application.yml": "server:\n  servlet:\n    context-path: ${BASE:/x}\n"})
	rc.Health.Path = ""
	openUnderPath(&rc, src)
	assert.Empty(t, rc.Health.Path)
}

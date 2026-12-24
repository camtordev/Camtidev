package stack_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
)

func paths(rep analysis.StackReport) []string {
	var out []string
	for _, c := range rep.Components {
		out = append(out, c.Path)
	}
	return out
}

func engines(rep analysis.StackReport) []string {
	var out []string
	for _, db := range rep.Databases {
		out = append(out, db.Engine)
	}
	return out
}

const (
	springPOM = `<project><artifactId>spring-boot-starter-web</artifactId></project>`
	mysqlPOM  = `<project><artifactId>spring-boot-starter-web</artifactId>` +
		`<artifactId>mysql-connector-j</artifactId></project>`
)

// HU-ANA-01, CA-ANA-01.1: a library that the author copied among the files of a server is not a component of its own,
// and neither is the copy of the project that an IDE leaves.
func TestANA01_1_FoldersThatAreNotApplications(t *testing.T) {
	const flask, express = "Flask==1.0\n", `{"scripts":{"start":"node app.js"},"dependencies":{"express":"4"}}`
	for name, files := range map[string]map[string]string{
		"bower": {"package.json": express, "public/bower_components/bootstrap/Gemfile": "gem 'jekyll'\n"},
		"library with scripts": {"requirements.txt": flask,
			"app/static/lazyload/package.json": `{"main":"x.js","scripts":{"build":"gulp"}}`},
		"template with composer": {"requirements.txt": flask, "app/static/admin/composer.json": `{"name":"a/b"}`},
		"library that supports react": {"package.json": express,
			"public/swiper/package.json": `{"main":"s.js","scripts":{"build":"x"},"devDependencies":{"react":"18"}}`},
		"copy of eclipse": {"pom.xml": springPOM, "bin/pom.xml": mysqlPOM},
		"packages of a virtual environment": {"requirements.txt": flask,
			"Lib/site-packages/x/package.json": `{"main":"x.js"}`},
	} {
		rep := detect(t, project(t, files))
		assert.Equal(t, []string{"."}, paths(rep), name)
		assert.Empty(t, rep.Databases, name)
	}
}

// HU-ANA-01, CA-ANA-01.1: the real frontends of a server stay, also in the folder that it gives to the browser.
func TestANA01_1_FrontendsOfAServerStay(t *testing.T) {
	const express = `{"scripts":{"start":"node app.js"},"dependencies":{"express":"4"}}`
	const vite = `{"private":true,"scripts":{"dev":"vite","build":"vite build"},"dependencies":{"react":"18"},` +
		`"devDependencies":{"vite":"5"}}`
	for _, dir := range []string{"client", "frontend", "admin", "public/panel"} {
		rep := detect(t, project(t, map[string]string{"package.json": express, dir + "/package.json": vite}))
		assert.Equal(t, []string{dir, "."}, paths(rep))
	}
	// A bin/ that is not a copy, and a service without a server around it.
	rep := detect(t, project(t, map[string]string{"bin/pom.xml": springPOM}))
	assert.Equal(t, []string{"bin"}, paths(rep))
	rep = detect(t, project(t, map[string]string{"static/api/package.json": express}))
	assert.Equal(t, []string{"static/api"}, paths(rep))
}

// HU-ANA-01, CA-ANA-01.2: what a comment turned off is not evidence, in any kind of file.
func TestANA01_2_CommentsAreNotEvidence(t *testing.T) {
	const off = `<project><artifactId>spring-boot-starter-web</artifactId><!-- <dependency>
		<artifactId>mysql-connector-j</artifactId></dependency> --><artifactId>h2</artifactId></project>`
	for name, files := range map[string]map[string]string{
		"xml and properties": {"pom.xml": off,
			"src/main/resources/application.properties": "#spring.datasource.url=jdbc:mysql://localhost/x\n"},
		"yaml": {"pom.xml": springPOM, "src/main/resources/application.yml": "spring:\n  # url: jdbc:mysql://h/x\n"},
		"gradle": {
			"build.gradle": "id 'org.springframework.boot'\nimplementation 'spring-boot'\n// 'mysql-connector-j'\n"},
		"compose": {"go.mod": "module x\n",
			"compose.yml": "services:\n  web:\n    build: .\n  # db:\n  #   image: mysql:8\n"},
		"requirements": {"requirements.txt": "flask\n# psycopg2\n"},
		"php": {
			"index.php": "<?php\n// new mysqli('localhost');\n# mysqli_connect('x')\n/* 'mysql:host=x' */\necho 1;"},
	} {
		rep := detect(t, project(t, files))
		require.Len(t, rep.Components, 1, name)
		assert.Empty(t, rep.Databases, name)
	}

	// An address has two slashes and a color its number sign, and neither starts a comment.
	rep := detect(t, project(t, map[string]string{"index.php": "<?php $c = '#fff'; $u = 'http://x'; " +
		"$db = new mysqli('localhost', 'root'); // the database\n"}))
	assert.Equal(t, []string{"mysql"}, engines(rep))
	assert.Equal(t, analysis.FrameworkUnknown, detect(t, project(t, map[string]string{
		"Gemfile": "# gem 'rails'\ngem 'sinatra'\n"})).Components[0].Framework)
}

// HU-ANA-01, CA-ANA-01.2: H2 runs inside the application. When the configuration chooses it, the driver of another
// engine is only there for another place; the databases of the tests say nothing.
func TestANA01_2_H2AndMySQL(t *testing.T) {
	const properties = "src/main/resources/application.properties"
	rep := detect(t, project(t, map[string]string{"pom.xml": mysqlPOM,
		properties: "spring.datasource.url=jdbc:h2:mem:x\n"}))
	assert.Equal(t, []string{"h2"}, engines(rep))
	rep = detect(t, project(t, map[string]string{"pom.xml": mysqlPOM,
		"src/test/resources/application.properties": "spring.datasource.url=jdbc:h2:mem:x\n"}))
	assert.Equal(t, []string{"mysql"}, engines(rep))
}

// HU-ANA-01, RP-21: a server whose port is in its code gets that one, and one that reads PORT keeps the default.
func TestANA01_PortOfTheCode(t *testing.T) {
	const express, flask = `{"dependencies":{"express":"4"}}`, "Flask==1.0\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  int
	}{
		"listen":       {map[string]string{"package.json": express, "server.js": "server.listen(8080);\n"}, 8080},
		"listen, text": {map[string]string{"package.json": express, "server.js": "app.listen('4000', f)\n"}, 4000},
		"set": {map[string]string{"package.json": express,
			"app.js": "app.set('port', 5050);\napp.listen(app.get('port'))\n"}, 5050},
		"variable": {map[string]string{"package.json": express, "app.js": "const port = 7000\napp.listen(port)\n"},
			7000},
		"reads PORT": {map[string]string{"package.json": express,
			"app.js": "if (!process.env.PORT) app.listen(8080)\n"}, 3000},
		"another PORT": {map[string]string{"package.json": express,
			"app.js": "app.listen(process.env.APP_PORT || 8080)"}, 3000},
		"comment": {map[string]string{"package.json": express, "app.js": "// app.listen(8080)\n"}, 3000},
		"browser": {map[string]string{"package.json": express, "public/js/x.js": "var port = 9999;\n"}, 3000},
		"flask": {map[string]string{"requirements.txt": flask,
			"app.py": "app.run(host='0.0.0.0', port=8081)\n"}, 8081},
		"flask, PORT": {map[string]string{"requirements.txt": flask,
			"app.py": "p = os.environ.get('PORT')\nrun(port=8081)"}, 5000},
		"yaml": {map[string]string{"pom.xml": springPOM,
			"src/main/resources/application.yml": "server:\n  servlet: x\n  port: 8085\n"}, 8085},
		"yaml, default": {map[string]string{"pom.xml": springPOM,
			"src/main/resources/application.yml": "server:\n  port: ${PORT:8086}\n"}, 8086},
		"yaml, other": {map[string]string{"pom.xml": springPOM,
			"src/main/resources/application.yml": "server:\n  x: 1\nmail:\n  port: 2525\n"}, 8080},
	} {
		rep := detect(t, project(t, c.files))
		require.Len(t, rep.Components, 1, name)
		assert.Equal(t, c.want, rep.Components[0].Port, name)
	}
}

// HU-ANA-01, CA-ANA-01.2: the example of the environment counts under its other usual names.
func TestANA01_2_NamesOfTheExampleEnvironment(t *testing.T) {
	for _, name := range analysis.EnvExamples {
		rep := detect(t, project(t, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`,
			name: "DATABASE_URL=postgres://u@h/x\nSMTP_HOST=h\n#GOOGLE_CLIENT_ID=\n"}))
		assert.Equal(t, []string{"postgresql"}, engines(rep), name)
		assert.True(t, rep.Mail, name)
		assert.False(t, rep.Login, name)
	}
}

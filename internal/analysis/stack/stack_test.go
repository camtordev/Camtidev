package stack_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/stack"
)

func fixture(name string) string {
	return filepath.Join("..", "..", "..", "testdata", "fixtures", name)
}

func detect(t *testing.T, dir string) analysis.StackReport {
	t.Helper()
	d, err := stack.NewEmbedded()
	require.NoError(t, err)
	rep, err := d.DetectStack(context.Background(), dir)
	require.NoError(t, err)
	return rep
}

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	return dir
}

// TestANA01_1_ComponentsOfFRS covers T-ANA-01.1 (CA-ANA-01.1): F-RS has a React frontend with npm and a Spring
// backend with Maven, each with its folder, language and version.
func TestANA01_1_ComponentsOfFRS(t *testing.T) {
	rep := detect(t, fixture("f-rs"))

	require.Len(t, rep.Components, 2)
	front, back := rep.Components[0], rep.Components[1]
	assert.Equal(t, "frontend", front.Path)
	assert.Equal(t, "javascript", front.Language)
	assert.Equal(t, "react", front.Framework)
	assert.Equal(t, "vite", front.Variant)
	assert.Equal(t, "npm", front.PackageManager)
	assert.NotEmpty(t, front.Version)
	assert.Equal(t, "backend", back.Path)
	assert.Equal(t, "java", back.Language)
	assert.Equal(t, "spring", back.Framework)
	assert.Equal(t, "maven", back.PackageManager)
	assert.NotEmpty(t, back.Version)
	assert.Equal(t, 8080, back.Port)
}

// TestANA01_2_DatabaseEngines covers T-ANA-01.2 (CA-ANA-01.2).
func TestANA01_2_DatabaseEngines(t *testing.T) {
	lar := detect(t, fixture("f-lar"))
	rs := detect(t, fixture("f-rs"))

	require.Len(t, lar.Databases, 1)
	assert.Equal(t, "mysql", lar.Databases[0].Engine)
	require.Len(t, rs.Databases, 1)
	assert.Equal(t, "postgresql", rs.Databases[0].Engine)
}

// TestANA01_3_EveryTechnologyPointsToAnExistingFile covers T-ANA-01.3 (CA-ANA-01.3).
func TestANA01_3_EveryTechnologyPointsToAnExistingFile(t *testing.T) {
	for _, name := range []string{"f-lar", "f-rs", "f-unk"} {
		root := fixture(name)
		rep := detect(t, root)
		require.NotEmpty(t, rep.Components, name)
		for _, c := range rep.Components {
			assert.FileExists(t, filepath.Join(root, filepath.FromSlash(c.Evidence)), "%s component %s", name, c.Path)
		}
		for _, db := range rep.Databases {
			assert.FileExists(t, filepath.Join(root, filepath.FromSlash(db.Evidence)), "%s database %s", name,
				db.Engine)
		}
	}
	lar := detect(t, fixture("f-lar"))
	assert.Equal(t, "composer.json", lar.Components[0].Evidence)
	assert.Equal(t, "laravel", lar.Components[0].Framework)
	assert.Equal(t, "composer", lar.Components[0].PackageManager)
}

// TestANA01_4_UnknownTechnologyIsNotGuessed covers T-ANA-01.4 (CA-ANA-01.4): F-UNK is marked unknown and the
// report suggests declaring it in the configuration file.
func TestANA01_4_UnknownTechnologyIsNotGuessed(t *testing.T) {
	rep := detect(t, fixture("f-unk"))

	require.Len(t, rep.Components, 1)
	assert.Equal(t, analysis.FrameworkUnknown, rep.Components[0].Framework)
	assert.Equal(t, "ruby", rep.Components[0].Language)
	require.Len(t, rep.Unknown, 1)
	assert.Contains(t, rep.Unknown[0].Suggestion, ".bunji/config.yml")
	assert.Equal(t, "Gemfile", rep.Unknown[0].Evidence)
}

// TestANA01_Rules checks details of the rules: priorities, TypeScript, lockfiles, ports, containers and hints.
func TestANA01_Rules(t *testing.T) {
	t.Run("laravel with a vite package.json is one php component", func(t *testing.T) {
		rep := detect(t, project(t, map[string]string{
			"composer.json":          `{"require":{"laravel/framework":"^13.0"}}`,
			"package.json":           `{"devDependencies":{"vite":"7"}}`,
			".env.example":           "DB_CONNECTION=pgsql\nMAIL_MAILER=smtp\n",
			"vendor/x/composer.json": `{}`,
		}))
		require.Len(t, rep.Components, 1)
		assert.Equal(t, "laravel", rep.Components[0].Framework)
		assert.Equal(t, "13.0", rep.Components[0].Version)
		assert.Equal(t, "postgresql", rep.Databases[0].Engine)
		assert.True(t, rep.Mail)
	})
	t.Run("typescript, pnpm and the port of the code", func(t *testing.T) {
		rep := detect(t, project(t, map[string]string{
			"api/package.json":   `{"dependencies":{"express":"4.19.2"}}`,
			"api/tsconfig.json":  `{}`,
			"api/pnpm-lock.yaml": "",
			"api/src/server.ts": "app.listen(process.env.PORT ?? 4100)\n" +
				"const u = process.env.DB_URL ?? 'http://localhost:7200/x'\n",
		}))
		require.Len(t, rep.Components, 1)
		c := rep.Components[0]
		assert.Equal(t, "typescript", c.Language)
		assert.Equal(t, "pnpm", c.PackageManager)
		assert.Equal(t, 4100, c.Port)
		assert.Equal(t, "4.19.2", c.Version)
		require.Len(t, rep.ServiceHints, 1)
		assert.Equal(t, "DB_URL", rep.ServiceHints[0].Variable)
	})
	t.Run("spring port and compose files", func(t *testing.T) {
		rep := detect(t, project(t, map[string]string{
			"pom.xml": "<parent><artifactId>spring-boot-starter-parent</artifactId><version>3.5.1</version></parent>",
			"src/main/resources/application.properties": "server.port=${PORT:8081}\n",
			"compose.yaml":                    "services:\n  db:\n    image: mariadb:11\n",
			".devcontainer/devcontainer.json": `{"dockerComposeFile": "docker-compose.yml"}`,
		}))
		assert.Equal(t, 8081, rep.Components[0].Port)
		assert.Equal(t, "3.5.1", rep.Components[0].Version)
		assert.Equal(t, "mysql", rep.Databases[0].Engine)
		assert.Equal(t, []analysis.Container{{Kind: "compose", File: "compose.yaml"},
			{Kind: "devcontainer", File: ".devcontainer/docker-compose.yml"}}, rep.Containers)
	})
	t.Run("a static site in the root", func(t *testing.T) {
		rep := detect(t, project(t, map[string]string{"index.html": "<html></html>"}))
		require.Len(t, rep.Components, 1)
		assert.Equal(t, "static", rep.Components[0].Language)
		assert.Equal(t, analysis.KindFrontend, rep.Components[0].Kind)
	})
}

// TestANA01_RuleFilesAreValidated checks that a broken rule file is an error that names the file.
func TestANA01_RuleFilesAreValidated(t *testing.T) {
	for name, content := range map[string]string{
		"unknown field":    "rules:\n  - {id: x, language: php, kind: backend, manifest: a, bogus: 1}\n",
		"missing manifest": "rules:\n  - {id: x, language: php, kind: backend}\n",
		"bad regex":        "rules:\n  - {id: x, language: php, kind: backend, manifest: a, contains_regex: '('}\n",
	} {
		_, err := stack.New(fstest.MapFS{"stack/bad.yaml": {Data: []byte(content)}})
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "bad.yaml", name)
	}
}

// TestSIM_LoginAndStorageAreReadFromEnvExample: a login provider or an S3 storage in .env.example is reported, so the
// sandbox can answer them with simulators (HU-SIM-02, HU-SIM-05).
func TestSIM_LoginAndStorageAreReadFromEnvExample(t *testing.T) {
	rep := detect(t, project(t, map[string]string{
		"package.json": `{"dependencies":{"express":"4.19.2"}}`,
		".env.example": "GOOGLE_CLIENT_ID=\nS3_ENDPOINT=\n",
	}))
	assert.True(t, rep.Login)
	assert.True(t, rep.Storage)
	none := detect(t, project(t, map[string]string{
		"package.json": `{"dependencies":{"express":"4.19.2"}}`, ".env.example": "PORT=3000\n",
	}))
	assert.False(t, none.Login)
	assert.False(t, none.Storage)
}

// TestSIM_FixturesDeclareTheirIntegrations: F-OAU (both variants) reports a login provider and the other fixtures of
// the simulators are detected as Node projects with the start command of their package.
func TestSIM_FixturesDeclareTheirIntegrations(t *testing.T) {
	for _, name := range []string{"f-oau/configurable", "f-oau/fixed"} {
		rep := detect(t, fixture(name))
		assert.True(t, rep.Login, name)
		assert.False(t, rep.Storage, name)
	}
	for _, name := range []string{"f-2fa", "f-ext"} {
		rep := detect(t, fixture(name))
		assert.False(t, rep.Login, name)
		require.NotEmpty(t, rep.Components, name)
		assert.Equal(t, "javascript", rep.Components[0].Language, name)
	}
}

// TestANA01_PrismaSchemaAndDatabaseURLShowTheEngine: the provider of a Prisma schema and the scheme of DATABASE_URL in
// .env.example name the database engine of a project that has no other signal.
func TestANA01_PrismaSchemaAndDatabaseURLShowTheEngine(t *testing.T) {
	prisma := detect(t, project(t, map[string]string{
		"package.json": `{"dependencies":{"@prisma/client":"4.16.1","express":"4.18.1"}}`,
		"src/prisma/schema.prisma": "datasource db {\n  provider = \"postgresql\"\n" +
			"  url      = env(\"DATABASE_URL\")\n}\n"}))
	require.Len(t, prisma.Databases, 1)
	assert.Equal(t, "postgresql", prisma.Databases[0].Engine)
	assert.Equal(t, "src/prisma/schema.prisma", prisma.Databases[0].Evidence)

	url := detect(t, project(t, map[string]string{
		"package.json": `{"dependencies":{"express":"4.18.1"}}`,
		".env.example": "DATABASE_URL=mysql://u:p@localhost/app\n"}))
	require.Len(t, url.Databases, 1)
	assert.Equal(t, "mysql", url.Databases[0].Engine)
}

// TestANA01_MetadataOnlyPackageJSONIsNoComponent: a vendored asset library with a package.json that declares no
// scripts, entry point or dependencies (open-iconic inside albumy/static) is not a second component of the app.
func TestANA01_MetadataOnlyPackageJSONIsNoComponent(t *testing.T) {
	r := detect(t, project(t, map[string]string{
		"requirements.txt":                       "Flask==1.1.2\n",
		"albumy/__init__.py":                     "from flask import Flask\n",
		"albumy/static/open-iconic/package.json": `{"name": "open-iconic", "version": "1.1.1", "keywords": ["icon"]}`,
		"tools/server/package.json":              `{"name": "srv", "main": "index.js"}`,
	}))
	var paths []string
	for _, c := range r.Components {
		paths = append(paths, c.Path)
	}
	assert.ElementsMatch(t, []string{".", "tools/server"}, paths, "a package.json with an entry point still counts")
}

// HU-ANA-01, HU-ANA-02: Rails and Gin are known, so that their routes are asked to them; another Ruby or Go project
// stays unknown.
func TestANA01_RailsAndGin(t *testing.T) {
	for want, files := range map[string]map[string]string{
		"rails":                   {"Gemfile": "source 'https://rubygems.org'\ngem 'rails', '6.1.4'\n"},
		"gin":                     {"go.mod": "module x\nrequire (\n\tgithub.com/gin-gonic/gin v1.10.0\n)\n"},
		analysis.FrameworkUnknown: {"go.mod": "module x\nrequire github.com/gin-gonic/gin v1.10.0 // indirect\n"},
	} {
		rep := detect(t, project(t, files))
		require.Len(t, rep.Components, 1)
		assert.Equal(t, want, rep.Components[0].Framework)
	}
}

// CA-SIM-02.1: a library that signs in with a provider is enough to simulate it, since many projects name the
// variables only in their README (storybooks).
func TestSIM02_LoginLibraryAsksForTheProvider(t *testing.T) {
	with := detect(t, project(t, map[string]string{"package.json": `{"dependencies":{"express":"4",` +
		`"passport-google-oauth20":"2"}}`}))
	assert.True(t, with.Login)
	without := detect(t, project(t, map[string]string{"package.json": `{"dependencies":{"express":"4",` +
		`"passport-local":"1"}}`}))
	assert.False(t, without.Login)
}

// CA-ANA-01.1: a server that also depends on react is a server; an application of create-react-app that also lists
// express is still a frontend.
func TestANA01_1_ServerWithReactAmongItsDependencies(t *testing.T) {
	const deps = `"dependencies":{"express":"4","react":"16"}}`
	server := detect(t, project(t, map[string]string{"package.json": `{"scripts":{"start":"node app.js"},` + deps}))
	assert.Equal(t, "express", server.Components[0].Framework)
	client := detect(t, project(t, map[string]string{
		"package.json": `{"scripts":{"start":"react-scripts start"},` + deps}))
	assert.Equal(t, "react", client.Components[0].Framework)
}

// CA-ANA-01.1: a project with the drivers of two engines uses the one of its configuration (OnlineShop); without a
// configuration both are reported.
func TestANA01_1_ConfiguredDatabaseWinsOverADriver(t *testing.T) {
	const pom = `<project><artifactId>spring-boot-starter-web</artifactId>` +
		`<artifactId>mysql-connector-java</artifactId><artifactId>postgresql</artifactId></project>`
	files := map[string]string{"pom.xml": pom}
	assert.Len(t, detect(t, project(t, files)).Databases, 2)

	files["src/main/resources/application.properties"] = "spring.datasource.url=jdbc:postgresql://localhost/perfume\n"
	rep := detect(t, project(t, files))

	require.Len(t, rep.Databases, 1)
	assert.Equal(t, "postgresql", rep.Databases[0].Engine)
}

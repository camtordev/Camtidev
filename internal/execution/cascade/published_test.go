package cascade

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/pypi"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

type index struct {
	version string
	pins    []pypi.Pin
	names   map[string]string
}

func (x *index) Python(_ context.Context, pins []pypi.Pin, _ []string) (string, int, error) {
	x.pins = pins
	return x.version, 0, nil
}

func (x *index) PackageOf(_ context.Context, module string) (string, error) {
	return x.names[module], nil
}

func files(t *testing.T, texts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range texts {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(text), 0o600))
	}
	return dir
}

func TestEJE02_PythonThatThePackagesWerePublishedFor(t *testing.T) {
	src := files(t, map[string]string{"requirements.txt": "greenlet==2.0.2\nFlask[async]==2.3.2 ; x\nredis>=4\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "python"}}}
	x := &index{version: "3.11"}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app"}
	e := &era{}

	assert.True(t, Cascade{Index: x}.usePublishedPython(t.Context(), src, &rc, f, e))
	assert.Equal(t, "3.11", rc.Components[0].BuildEnv[runtimeVars["python"]])
	assert.Equal(t, []pypi.Pin{{Name: "greenlet", Version: "2.0.2"}, {Name: "flask", Version: "2.3.2"}}, x.pins)
	assert.False(t, Cascade{Index: x}.usePublishedPython(t.Context(), src, &rc, f, e), "only once")
}

func TestEJE02_ModuleWhosePackageIsLookedUp(t *testing.T) {
	src := files(t, map[string]string{"requirements.txt": "Django\n"})
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Path: ".", Language: "python"}}}
	c := Cascade{Index: &index{names: map[string]string{"admin-honeypot": "django-admin-honeypot"}}}
	assert.Equal(t, []string{"other"}, c.installFound(t.Context(), &rc, src, []string{"admin-honeypot", "other"}))
	assert.Contains(t, rc.Components[0].BuildEnv[railpackInstallCmd], "pip install django-admin-honeypot")
}

func TestEJE02_PackagesOfTheFolderAbove(t *testing.T) {
	src := files(t, map[string]string{
		"package.json":            `{"devDependencies":{"@tailwindcss/vite":"^4.1.17","express":"^4","vite":"^7"}}`,
		"frontend/package.json":   `{"scripts":{"build":"vite build"},"devDependencies":{"vite":"^6"}}`,
		"frontend/vite.config.js": `import tailwindcss from "@tailwindcss/vite"; import v from "vite"`,
	})
	dir := filepath.Join(src, "frontend")
	pkg, ok := readPackage(dir)
	require.True(t, ok)
	c := recipe.Component{Name: "frontend"}
	log := "Error [ERR_MODULE_NOT_FOUND]: Cannot find package '@tailwindcss/vite' imported from /app/x.mjs"
	assert.True(t, installParents(&c, src, dir, pkg, log))
	assert.Equal(t, installAlso+"@tailwindcss/vite@^4.1.17 && npm run build", c.BuildEnv[railpackBuildCmd])
	assert.False(t, installParents(&c, src, dir, pkg, log), "only once")
	assert.False(t, installParents(&recipe.Component{}, src, dir, pkg, "Cannot find module './config.json'"))
}

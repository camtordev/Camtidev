package stack_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-ANA-01.1: a Python project without any manifest is recognized by its code, at the folder that runs it, and only
// when no manifest shows a server.
func TestANA01_1_PythonWithoutManifest(t *testing.T) {
	const manage = "import os\nif __name__ == '__main__':\n    from django.core.management import execute\n"
	const flask = "from flask import Flask\napp = Flask(__name__)\n"
	for name, c := range map[string]struct {
		files           map[string]string
		framework, path string
	}{
		"django in a subfolder": {map[string]string{"site/manage.py": manage, "site/blog/models.py": ""},
			"django", "site"},
		"django with the styles of npm": {map[string]string{"manage.py": manage, "package.json": `{"name":"x"}`},
			"django", "."},
		"flask file": {map[string]string{"app.py": flask, "index.html": "<p>"}, "flask", "."},
		"flask package": {map[string]string{"run.py": "from shop import app\n", "shop/__init__.py": flask}, "flask",
			"."},
		"the nearest one": {map[string]string{"a/b/app.py": flask, "web/main.py": flask}, "flask", "web"},
	} {
		rep := detect(t, project(t, c.files))
		require.Len(t, rep.Components, 1, name)
		assert.Equal(t, c.framework, rep.Components[0].Framework, name)
		assert.Equal(t, c.path, rep.Components[0].Path, name)
		assert.Equal(t, "python", rep.Components[0].Language, name)
	}

	// The manifest wins, wherever it is, and a manage.py of another tool is not Django.
	rep := detect(t, project(t, map[string]string{"requirements.txt": "Django==5.1\n", "source/manage.py": manage}))
	require.Len(t, rep.Components, 1)
	assert.Equal(t, ".", rep.Components[0].Path)
	rep = detect(t, project(t, map[string]string{"go.mod": "module x\n", "tools/app.py": flask}))
	require.Len(t, rep.Components, 1)
	assert.Equal(t, "go", rep.Components[0].Language)
	assert.Empty(t, detect(t, project(t, map[string]string{"manage.py": "print('x')\n"})).Components)
}

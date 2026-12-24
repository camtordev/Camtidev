package stack_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-ANA-01.1: a Python framework is recognized where each tool keeps the dependencies: requirements files that include
// others, pyproject.toml (Poetry and the standard one) and Pipfile. A name that only starts like it is another package.
func TestANA01_1_PythonDependenciesOfEveryTool(t *testing.T) {
	for name, c := range map[string]struct {
		files    map[string]string
		want, db string
	}{
		"split requirements": {map[string]string{"requirements.txt": "-r requirements/prod.txt\n",
			"requirements/prod.txt":   "-r common.txt\npsycopg2==2.9\n",
			"requirements/common.txt": "-r prod.txt\nFlask==0.12\n"}, "flask", "postgres"},
		"poetry": {map[string]string{"pyproject.toml": "[tool.poetry.dependencies]\npython = \"^3.11\"\n" +
			"Django = \"^5.0\"\nmysqlclient = \"*\"\n"}, "django", "mysql"},
		"standard": {map[string]string{"pyproject.toml": "[project]\ndependencies = [\n" +
			"  \"fastapi[all]>=0.110\",\n]\n"}, "fastapi", ""},
		"pipenv": {map[string]string{"Pipfile": "[packages]\nflask = \"*\"\n"}, "flask", ""},
	} {
		rep := detect(t, project(t, c.files))
		require.Len(t, rep.Components, 1, name)
		assert.Equal(t, c.want, rep.Components[0].Framework, name)
		if c.db != "" {
			require.Len(t, rep.Databases, 1, name)
			assert.Contains(t, rep.Databases[0].Engine, c.db, name)
		}
	}
	assert.Empty(t, detect(t, project(t, map[string]string{"pyproject.toml": "[project]\ndependencies = " +
		"[\"django-environ>=0.1\"]\n"})).Components)
}

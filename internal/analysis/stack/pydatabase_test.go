package stack_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-ANA-01.1, CA-DAT-01.3: the code of a Python project gives its database when no other file does, and chooses
// between its drivers. A line turned off, a test or the address of an example are not signals, and SQLite stays the
// default.
func TestANA01_1_DatabaseOfThePythonCode(t *testing.T) {
	mysql, postgres := []string{"mysql"}, []string{"postgresql"}
	const django = "DATABASES = {'default': {'ENGINE': 'django.db.backends."
	for name, c := range map[string]struct {
		requirements, file, code string
		want                     []string
	}{
		"django mysql":      {"django\n", "shop/settings.py", django + "mysql', 'HOST': 'localhost'}}", mysql},
		"django postgresql": {"django\n", "shop/settings.py", django + "postgresql'}}", postgres},
		"django sqlite": {"django\n", "shop/settings.py", django + "sqlite3'}}\n    # 'ENGINE': " +
			"'django.db.backends.mysql',\n'''\n'ENGINE': 'django.db.backends.mysql'\n'''\n", nil},
		"both engines":   {"django\n", "shop/settings.py", django + "sqlite3'}}\nif P:\n  " + django + "mysql'}}", nil},
		"flask address":  {"flask\n", "config.py", "URI = 'mysql+pymysql://root:1@localhost/x'", mysql},
		"default value":  {"flask\n", "config.py", "URI = os.getenv('DB', f'postgresql://{user}@db/x')", postgres},
		"off":            {"flask\n", "config.py", "# URI = 'mysql://root@h/x'\nURI = 1  # 'mysql://root@h/x'\n", nil},
		"prefix":         {"flask\n", "config.py", "uri = uri.replace('postgres://', 'postgresql://', 1)", nil},
		"test":           {"flask\n", "tests/test_app.py", "URI = 'mysql://root@localhost/x'", nil},
		"driver":         {"flask\n", "app.py", "import pymysql\n", mysql},
		"driver, sqlite": {"flask\n", "app.py", "import pymysql\nURI = 'sqlite:///app.db'\n", nil},
		"two drivers": {"flask\npsycopg2\nmysqlclient\n", "config.py", "URI = 'mysql://root@localhost/x'",
			mysql},
		"other driver": {"flask\npsycopg2\n", "config.py", "URI = 'mysql://root@localhost/x'", postgres},
		"not python":   {"", "tool.py", "URI = 'mysql://root@localhost/x'", nil},
	} {
		files := map[string]string{c.file: c.code, "package.json": `{"dependencies": {"express": "4"}}`}
		if c.requirements != "" {
			files["requirements.txt"] = c.requirements
		}
		var got []string
		for _, db := range detect(t, project(t, files)).Databases {
			got = append(got, db.Engine)
		}
		assert.Equal(t, c.want, got, name)
	}
}

// CA-ANA-01.1: with the settings of Django in several files, the ones that manage.py loads give the database.
func TestANA01_1_DatabaseOfTheSettingsThatDjangoLoads(t *testing.T) {
	files := map[string]string{"requirements.txt": "django\n",
		"shop/settings/dev.py":  "DATABASES = {'default': {'ENGINE': 'django.db.backends.sqlite3'}}",
		"shop/settings/prod.py": "DATABASES = {'default': {'ENGINE': 'django.db.backends.mysql'}}"}
	manage := "os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'shop.settings."

	files["manage.py"] = manage + "dev')"
	assert.Empty(t, detect(t, project(t, files)).Databases)

	files["manage.py"] = manage + "prod')"
	dbs := detect(t, project(t, files)).Databases
	require.Len(t, dbs, 1)
	assert.Equal(t, "mysql", dbs[0].Engine)
	assert.Equal(t, "shop/settings/prod.py", dbs[0].Evidence)
}

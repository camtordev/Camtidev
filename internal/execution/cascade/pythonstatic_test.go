package cascade

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// HU-EJE-06: the projects of Django that put a hash in the names of their static files get the list of them before the
// server starts, whatever starts it. Without it every page of eduzen/website was an error.
func TestEJE06_CollectsStaticFiles(t *testing.T) {
	const settings = "WSGI_APPLICATION = 'x.wsgi.application'\n" +
		"STATICFILES_STORAGE = 'whitenoise.storage.CompressedManifestStaticFilesStorage'\n"
	const collect = "python manage.py collectstatic --noinput; "
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"gunicorn": {map[string]string{"requirements.txt": "Django\ngunicorn\n", "manage.py": managePy},
			collect + "python manage.py migrate --noinput && gunicorn --bind 0.0.0.0:$PORT x.wsgi:application"},
		"procfile": {map[string]string{"requirements.txt": "Django\ngunicorn\n", "manage.py": managePy,
			"Procfile": "web: gunicorn x.wsgi\n"}, collect + "gunicorn x.wsgi"},
		"own server": {map[string]string{"requirements.txt": "Django\n", "src/manage.py": managePy},
			"cd src && " + collect + runDjango},
	} {
		c.files["x/settings.py"] = settings
		assert.Equal(t, c.want, python(t, "django", time.Time{}, c.files).BuildEnv[railpackStartCmd], name)
	}
}

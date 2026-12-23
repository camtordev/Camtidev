package mount_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const microblogFactory = `from flask import Flask


def create_app(config_class=Config):
    app = Flask(__name__)

    from app.errors import bp as errors_bp
    app.register_blueprint(errors_bp)

    from app.auth import bp as auth_bp
    app.register_blueprint(auth_bp, url_prefix='/auth')

    from app.api import bp as api_bp
    app.register_blueprint(api_bp)

    from app.admin import bp as admin_bp
    app.register_blueprint(admin_bp, url_prefix='/admin')
    return app
`

const microblogAuthRoutes = `from flask import render_template
from app.auth import bp


@bp.route('/login', methods=['GET', 'POST'])
def login():
    return render_template('auth/login.html')
`

// TestFlask_RegisterBlueprintOverridesOwnPrefix mounts each blueprint of an application factory as microblog
// does: the url_prefix of register_blueprint wins over the one of Blueprint(...), which applies when the register
// gives none (HU-ANA-04, CA-ANA-04.1).
func TestFlask_RegisterBlueprintOverridesOwnPrefix(t *testing.T) {
	table := scan(t, map[string]string{
		"app/__init__.py": microblogFactory,
		"app/auth/__init__.py": "from flask import Blueprint\n\nbp = Blueprint('auth', __name__)\n\n" +
			"from app.auth import routes\n",
		"app/auth/routes.py":     microblogAuthRoutes,
		"app/errors/__init__.py": "from flask import Blueprint\n\nbp = Blueprint('errors', __name__)\n",
		"app/errors/handlers.py": "from app.errors import bp\n\n@bp.app_errorhandler(404)\ndef nf(e): pass\n",
		"app/api/__init__.py":    "from flask import Blueprint\nbp = Blueprint('api', __name__, url_prefix='/api')\n",
		"app/api/users.py":       "from app.api import bp\n\n@bp.get('/users/<int:id>')\ndef get_user(id): pass\n",
		"app/admin/__init__.py":  "from flask import Blueprint\nbp = Blueprint('admin', __name__, url_prefix='/adm')\n",
		"app/admin/views.py":     "from app.admin import bp\n\n@bp.route('/')\ndef index(): pass\n",
	})

	assert.Equal(t, []string{"/auth"},
		table.Prefixes("app/auth/routes.py", lineOf(t, microblogAuthRoutes, "/login")))
	assert.Equal(t, []string{"/auth"},
		table.Prefixes("app/auth/routes.py", lineOf(t, microblogAuthRoutes, "def login")),
		"the line of the function under the decorator")
	assert.Equal(t, []string{"/api"}, table.Prefixes("app/api/users.py", 3), "Blueprint url_prefix")
	assert.Equal(t, []string{"/admin"}, table.Prefixes("app/admin/views.py", 3), "register overrides Blueprint")
	assert.Nil(t, table.Prefixes("app/errors/handlers.py", 3))
}

// TestFlask_RelativeImports follows the relative imports of flasky: the factory imports the blueprint from .auth
// and the views take it from the package with "from . import auth".
func TestFlask_RelativeImports(t *testing.T) {
	table := scan(t, map[string]string{
		"app/__init__.py": "def create_app():\n    from .main import main as main_blueprint\n" +
			"    app.register_blueprint(main_blueprint)\n    from .auth import auth as auth_blueprint\n" +
			"    app.register_blueprint(auth_blueprint, url_prefix='/auth')\n",
		"app/auth/__init__.py": "auth = Blueprint('auth', __name__)\n\nfrom . import views\n",
		"app/auth/views.py":    "from . import auth\nfrom ..models import User\n\n@auth.route('/login')\n",
		"app/main/__init__.py": "from flask import Blueprint\n\nmain = Blueprint('main', __name__)\n",
		"app/main/views.py":    "from . import main\n\n@main.route('/')\ndef index(): pass\n",
	})

	assert.Equal(t, []string{"/auth"}, table.Prefixes("app/auth/views.py", 4))
	assert.Nil(t, table.Prefixes("app/main/views.py", 3))
}

const bluelogFactory = `from flask import Flask
from bluelog.blueprints.admin import admin_bp
from bluelog.blueprints.auth import auth_bp
from bluelog.blueprints.blog import blog_bp


def register_blueprints(app):
    app.register_blueprint(blog_bp)
    app.register_blueprint(admin_bp, url_prefix='/admin')
    app.register_blueprint(auth_bp, url_prefix='/auth')


app = Flask('bluelog')


@app.route('/health')
def health():
    return 'ok'
`

// TestFlask_BlueprintAndRoutesInOneFile mounts the routes of a module that defines its blueprint and its views,
// as bluelog does, and leaves the routes of the application itself without a prefix.
func TestFlask_BlueprintAndRoutesInOneFile(t *testing.T) {
	table := scan(t, map[string]string{
		"bluelog/__init__.py":            bluelogFactory,
		"bluelog/blueprints/admin.py":    "admin_bp = Blueprint('admin', __name__)\n\n@admin_bp.route('/settings')\n",
		"bluelog/blueprints/auth.py":     "auth_bp = Blueprint('auth', __name__)\n\n@auth_bp.route('/login')\n",
		"bluelog/blueprints/blog.py":     "blog_bp = Blueprint('blog', __name__)\n\n@blog_bp.route('/')\n",
		"bluelog/blueprints/__init__.py": "",
	})

	assert.Equal(t, []string{"/admin"}, table.Prefixes("bluelog/blueprints/admin.py", 3))
	assert.Equal(t, []string{"/auth"}, table.Prefixes("bluelog/blueprints/auth.py", 3))
	assert.Nil(t, table.Prefixes("bluelog/blueprints/blog.py", 3))
	assert.Nil(t, table.Prefixes("bluelog/__init__.py", lineOf(t, bluelogFactory, "/health")))
}

const twoBlueprints = `from flask import Blueprint

public = Blueprint('public', __name__)
private = Blueprint('private', __name__, url_prefix='/private')


@public.route('/about')
def about(): pass


@private.route('/panel')
@login_required
def panel(): pass
`

// TestFlask_NestedAndPerLine nests a blueprint registered on another one under its prefix and, in a file with two
// blueprints, gives each route the prefix of the blueprint that decorates it.
func TestFlask_NestedAndPerLine(t *testing.T) {
	table := scan(t, map[string]string{
		"site/app.py": "from site.parent import parent\nfrom site.child import child\n" +
			"parent.register_blueprint(child, url_prefix='/child')\n" +
			"app.register_blueprint(parent, url_prefix='/parent')\n",
		"site/parent.py":   "parent = Blueprint('parent', __name__)\n",
		"site/child.py":    "child = Blueprint('child', __name__)\n\n@child.route('/x')\ndef x(): pass\n",
		"site/two.py":      twoBlueprints,
		"site/orphan.py":   "orphan = Blueprint('orphan', __name__)\n\n@orphan.route('/y')\ndef y(): pass\n",
		"site/__init__.py": "",
	})

	assert.Equal(t, []string{"/parent/child"}, table.Prefixes("site/child.py", 3))
	assert.Nil(t, table.Prefixes("site/two.py", lineOf(t, twoBlueprints, "/about")))
	assert.Equal(t, []string{"/private"}, table.Prefixes("site/two.py", lineOf(t, twoBlueprints, "def panel")))
	assert.Nil(t, table.Prefixes("site/orphan.py", 3), "an unregistered blueprint without url_prefix")
}

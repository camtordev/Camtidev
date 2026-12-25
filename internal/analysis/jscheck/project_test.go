package jscheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// HU-ANA-03: the checks are followed from the route to the controller and to the functions of other files, each
// argument to its parameter (wde-online-shop).
func TestANA03_FunctionsOfOtherFiles(t *testing.T) {
	got := scan(t, map[string]string{
		"routes/auth.routes.js": "const auth = require('../controllers/auth');\nconst router = express.Router();\n" +
			"router\n  .route('/signup')\n  .get(auth.show)\n  .post(auth.signup);\nmodule.exports = router;\n",
		"controllers/auth.js": `const { valid, same } = require('../util/validation');
const { flashData } = require('../util/flash');
const User = require('../models/user');
async function signup(req, res, next) {
  const { email, password, name } = req.body;
  const data = { errorMessage: 'Exists!', email };
  if (!valid(email, password, name) || !same(email, req.body['confirm-email'])) {
    return flashData(req, { errorMessage: 'Check it' }, () => res.redirect('/signup'));
  }
  try {
    const existing = await User.getUser(email);
    if (existing) { return flashData(req, data, function () { res.redirect('/signup'); }); }
  } catch (error) { return next(error); }
  res.redirect('/login');
}
module.exports = { show, signup };
`,
		"util/validation.js": `function credentials(email, password) {
  return email && email.includes('@') && password && password.trim().length > 5;
}
const isEmpty = (value) => !value || value.trim() == '';
function valid(mail, pass, name) {
  if (!credentials(mail, pass)) { return false; }
  if (isEmpty(name)) return false;
  return true;
}
module.exports = { valid, same: (a, b) => a === b };
`,
		"models/user.js": `class User {
  static async getUser(email) {
    const [results] = await db.get().query(` + "`SELECT * FROM users\n WHERE email = ?`" + `, [email]);
    return results[0];
  }
}
module.exports = User;
`,
		"util/flash.js": "module.exports = { flashData(req, data, then) { req.session.data = data; } };\n",
	})
	assert.Equal(t, []string{"email required", "email email", "password required", "password minLength 6",
		"name required", "confirm-email custom equalTo:email", "email unique", "POST /signup"}, got)
}

// HU-ANA-03: a class of TypeScript, a function that catches the errors, a check before the handler and a service that
// throws.
func TestANA03_ClassesAndMiddleware(t *testing.T) {
	got := scan(t, map[string]string{
		"src/routes.ts": "import { Router } from 'express';\nimport users, { check } from './users';\n" +
			"import * as guard from './guard';\nexport const router: Router = Router();\n" +
			"router.put('/users/:id', [check, guard.all], wrap(users.save));\n",
		"src/users.ts": `import { create } from './service.js';
export const check = (req: Request, res: Response, next: NextFunction) => {
  if (!(req.body as Form).name) { return res.status(422).send(); }
  next();
};
class Users {
  save = async ({ body }: Request, res: Response) => { await create(body); res.json({}); };
}
export default new Users();
`,
		"src/guard.ts": "export function all(req, res, next) { if (!req.user) return res.sendStatus(401); next(); }\n",
		"src/service.ts": "export async function create({ email }: { email: string }) {\n" +
			"  if (!isEmail(email)) throw new Error('Bad');\n}\n",
	})
	assert.Equal(t, []string{"name required", "email email", "PUT /users/:id"}, got)
}

// HU-ANA-03: the routes of a function that gets the application and its controller (simple-node-blog).
func TestANA03_RoutesOfAFunction(t *testing.T) {
	files := map[string]string{
		"app.js":    "require('./routes')(app, require('./my'));\n",
		"routes.js": "module.exports = function (app, my) { app.post('/save', my.access, my.save); };\n",
		"my.js": "exports.access = function (req, res, next) { next(); };\nexports.save = function (req, res) {\n" +
			"  if (req.body.tag != '') { save(); } else { res.redirect('back'); return; }\n};\n",
	}
	assert.Equal(t, []string{"tag required", "POST /save"}, scan(t, files))

	files["other.js"] = "require('./routes')(app, require('./admin'));\n"
	assert.Empty(t, scan(t, files), "two controllers: nobody knows which one")
}

// CA-ANA-04.1: the functions that call each other end, and the ones too far are not followed.
func TestANA03_BoundsOfTheFollowing(t *testing.T) {
	assert.Empty(t, scan(t, map[string]string{"a.js": "const f = (x) => g(x);\nconst g = (x) => f(x);\nconst h = h;\n" +
		"const p = !q;\nconst q = !p;\n" +
		"app.post('/x', (req, res) => { if (!f(req.body.a) || p) return res.status(400).end(); " +
		"f(req.body); h(req); });\n"}))
	const start = "app.post('/x', (req, res) => { if (!one(req.body.a)) return res.status(400).end(); });\n" +
		"const one = (x) => two(x);\nconst two = (x) => three(x);\n"
	assert.Equal(t, []string{"a required", "POST /x"},
		scan(t, map[string]string{"a.js": start + "const three = (x) => !!x;\n"}))
	assert.Empty(t, scan(t, map[string]string{"a.js": start +
		"const three = (x) => four(x);\nconst four = (x) => !!x;\n"}))
}

// CA-ANA-04.3: a file with errors does not stop the others, and the code of the browser and of the tests is not read.
func TestANA03_FilesThatAreNotOfTheServer(t *testing.T) {
	const code = "app.post('/x', (req, res) => { if (!req.body.a) return res.status(400).end(); });\n"
	assert.Equal(t, []string{"a required", "POST /x"}, scan(t, map[string]string{
		"app.js": code, "public/js/app.js": code, "test/app.js": code, "app.test.js": code,
		"broken.js": "const { = ;;(", "empty.js": ""}))
}

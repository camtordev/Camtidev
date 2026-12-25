package jscheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// validated returns the rules of a handler that calls a function of the project.
func validated(t *testing.T, function, code string) []string {
	t.Helper()
	got := scan(t, map[string]string{"validate.js": "module.exports = " + function + ";\n",
		"app.js": "const validate = require('./validate');\n" +
			"app.post('/x', async (req, res, next) => {\n" + code + "\n});\n"})
	if len(got) == 0 {
		return got
	}
	return got[:len(got)-1]
}

const (
	noted = "(data) => {\n  const errors = {};\n  if (!data.a) { errors.a = 'Required'; }\n" +
		"  if (data.b.length < 3) errors.b = 'Short';\n"
	early = "function ({ a, b }) {\n  if (!a) return { error: 'Required' };\n" +
		"  if (b.length < 3) { return { error: 'Short' }; }\n  return { value: a };\n}"
	bad = " return res.status(400).end();"
)

// HU-ANA-03: a function that returns the errors of the form says its rules when who calls refuses for them.
func TestANA03_FunctionsThatReturnErrors(t *testing.T) {
	for name, c := range map[string][2]string{
		"keys": {noted + "  return errors;\n}", "const e = validate(req.body);\n" +
			"if (Object.keys(e).length > 0)" + bad},
		"empty": {noted + "  return errors;\n}", "const e = await validate(req.body);\nif (!isEmpty(e))" + bad},
		"right": {noted + "  return errors;\n" +
			"}", "if (Object.keys(validate(req.body)).length === 0) { save(); } else {" + bad + " }"},
		"valid": {noted + "  return { errors, isValid: isEmpty(errors) };\n" +
			"}", "const { errors, isValid } = validate(req.body);\nif (!isValid)" + bad},
		"a part": {noted + "  return { errors };\n}", "const r = validate(req.body);\n" +
			"if (Object.keys(r.errors).length)" + bad},
		"valid, keys": {noted + "  return { ok: Object.keys(errors).length === 0 };\n" +
			"}", "const r = validate(req.body);\nif (!r.ok)" + bad},
		"list": {"(d) => {\n  const list = [];\n  if (!d.a) list.push('a');\n" +
			"  if (d.b.length < 3) list.push('b');\n  return list;\n}",
			"const list = validate(req.body);\nif (list.length) { return res.render('x', { list }); }"},
		"message": {"(d) => {\n  let m = '';\n  if (!d.a) m = 'a';\n  if (d.b.length < 3) { m = 'b'; }\n" +
			"  return m;\n}",
			"const problem = validate(req.body);\nif (problem)" + bad},
		"message at once": {"(d) => {\n  if (!d.a) return 'a';\n  if (d.b.length < 3) return 'b';\n  return null;\n}",
			"const problem = validate(req.body);\nif (problem)" + bad},
		"flag": {"(d) => {\n  let valid = true;\n  if (!d.a) valid = false;\n" +
			"  if (d.b.length < 3) valid = false;\n  return valid;\n}",
			"if (!validate(req.body))" + bad},
		"error at once":     {early, "const { error } = validate(req.body);\nif (error)" + bad},
		"error of a result": {early, "const result = validate(req.body);\nif (result.error)" + bad},
		"valid at once": {"(d) => {\n  if (!d.a) return { valid: false };\n" +
			"  if (d.b.length < 3) return { valid: false };\n" +
			"  return { valid: true };\n}", "const { valid } = validate(req.body);\nif (!valid)" + bad},
		"throws": {noted + "  if (Object.keys(errors).length) throw new Error('x');\n}", "validate(req.body);"},
	} {
		assert.Equal(t, []string{"a required", "b minLength 3"}, validated(t, c[0], c[1]), name)
	}
}

// CA-ANA-04.1: the errors that nobody refuses the form for say nothing.
func TestANA03_ErrorsWithoutRefusal(t *testing.T) {
	for name, c := range map[string][2]string{
		"nobody looks": {noted + "  return errors;\n}", "const errors = validate(req.body);\nsave();"},
		"only told": {noted + "  return errors;\n}", "const e = validate(req.body);\n" +
			"if (Object.keys(e).length) { console.log(e); }"},
		"always there": {noted + "  return errors;\n}", "const e = validate(req.body);\nif (e)" + bad},
		"another part": {noted + "  return { errors, name: data.a };\n" +
			"}", "const { name } = validate(req.body);\nif (name)" + bad},
		"the other way": {noted + "  return errors;\n}", "const e = validate(req.body);\n" +
			"if (!Object.keys(e).length)" + bad},
		"starts with one": {"(d) => {\n  const errors = ['x'];\n  if (!d.a) errors.push('a');\n" +
			"  return errors;\n}", "if (validate(req.body).length)" + bad},
		"another result": {early, "const { value } = validate(req.body);\nif (value)" + bad},
	} {
		assert.Empty(t, validated(t, c[0], c[1]), name)
	}
}

// HU-ANA-03: a service refuses with an error, and gets the object of the form inside another one
// (node-express-realworld-example-app).
func TestANA03_ServicesThatThrow(t *testing.T) {
	const unique = `const taken = async (email: string, username: string) => {
  const one = await prisma.user.findUnique({ where: { email }, select: { id: true } });
  const two = await prisma.user.findUnique({ where: { username } });
  if (one || two) { throw new HttpException(422, { errors: { ...(one ? { email: ['taken'] } : {}) } }); }
};
`
	files := map[string]string{
		"src/users.ts": `import { createUser } from './service';
const router = Router();
router.post('/users', async (req: Request, res: Response, next: NextFunction) => {
  try {
    const user = await createUser({ ...req.body.user, demo: false });
    res.status(201).json({ user });
  } catch (error) { next(error); }
});
export default router;
`,
		"src/service.ts": unique + `export const createUser = async (input: Input): Promise<User> => {
  const email = input.email?.trim();
  const { username, demo } = input;
  if (!email) { throw new HttpException(422, { errors: { email: ["can't be blank"] } }); }
  if (!demo) { throw new HttpException(422, {}); }
  await taken(email, username);
  return prisma.user.create({ data: { email } });
};
`,
	}
	assert.Equal(t, []string{"email required", "email unique", "username unique", "POST /users"}, scan(t, files))

	assert.Equal(t, []string{"email unique", "POST /x"}, scan(t, map[string]string{
		"app.js": "const { Users } = require('./users');\nconst users = new Users();\n" +
			"app.post('/x', wrap(async (req, res) => { res.json(await users.add(req.body)); " +
			"await users.add(req.body); }));\n",
		"users.js": "class Users {\n  async find(email) { return User.findOne({ email }); }\n" +
			"  async add(data) {\n    if (await this.find(data.email)) { throw new Error('Taken'); }\n  }\n}\n" +
			"module.exports = { Users };\n",
	}))
}

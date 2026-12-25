package jscheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// HU-ANA-03: the chains of express-validator are the rules of the form, wherever the route takes them from
// (voting-app-node, bestbags-nodejs-ecommerce, placement-cell).
func TestANA03_ChainsOfExpressValidator(t *testing.T) {
	const chains = `[
  check('email', 'Bad').isEmail().custom((email, { req }) =>
    User.findOne({ email: req.body.email }).then(user => { if (user) { throw new Error('Taken'); } })),
  check('name').exists().trim().matches(/^[a-z ]+$/).withMessage('Letters'),
  check('password').not().isEmpty().isLength({ min: 5 }),
  check('password2').custom((again, { req }) => again === req.body.password),
  check('age').optional().isInt({ min: 18, max: 99 }),
  check('kind').isIn(['a', 'b']),
  check('note').exists(),
  check('extra').if((v, { req }) => req.body.kind === 'a').notEmpty(),
]`
	want := []string{"email email", "email required", "email unique", "name pattern ^[a-z ]+$", "name required",
		"password required", "password minLength 5", "password2 custom equalTo:password", "age min 18", "age max 99",
		"kind enum a,b", "kind required", "POST /x"}
	const imports = "const { check, validationResult } = require('express-validator');\n"
	for name, files := range map[string]map[string]string{
		"a list": {"app.js": imports + "const rules = " + chains + ";\n" +
			"app.post('/x', rules, (req, res) => save());"},
		"another file, in TypeScript": {
			"rules.ts": "import { check } from 'express-validator/check';\nexport const rules = " + chains + ";",
			"app.ts": "import { rules } from './rules';\n" +
				"import { validationResult } from 'express-validator/check';\n" +
				"router.post('/x', auth, rules, (req, res) => save());"},
		"a function": {"app.js": imports + "const rules = () => { return " + chains + "; };\n" +
			"app.post('/x', [rules(), (req, res) => save()]);"},
		"the case of a switch": {"app.js": imports + "const rules = (method) => { switch (method) {\n case 'other': " +
			"return [check('z').notEmpty()];\n case 'make': { return " + chains + "; }\n} };\n" +
			"app.post('/x', rules('make'), (req, res) => save());"},
		"given to a function": {"app.js": imports + "app.post('/x', validate(" + chains + "), (req, res) => save());"},
	} {
		t.Run(name, func(t *testing.T) { assert.ElementsMatch(t, want, scan(t, files)) })
	}
}

// HU-ANA-03: the first versions of the library start the chains from the request, and a check can be a function that
// rejects or that ends with a yes or a no.
func TestANA03_ChainsInsideTheHandler(t *testing.T) {
	want := []string{"name required", "email email", "email required", "password2 custom equalTo:password"}
	assert.ElementsMatch(t, want,
		handler(t, "req.checkBody('name', 'Needed').notEmpty();\nreq.checkBody('email', 'Bad').isEmail();\n"+
			"req.assert('password2', 'Different').equals(req.body.password);\nconst errors = req.validationErrors();\n"+
			"if (errors) return res.render('x', { errors });\nsave();"))
	const start = "const { body, validationResult } = require('express-validator');\n"
	assert.ElementsMatch(t, []string{"email unique", "POST /x"}, scan(t, map[string]string{"app.js": start +
		"app.post('/x', body('email').custom(async (value) => {\n" +
		"  const user = await User.findOne({ email: value });\n  if (user) return Promise.reject('Taken');\n" +
		"}), (req, res) => save());"}))
}

// HU-ANA-03: what is not a chain of the library, or nobody asks for its result, says nothing of the form.
func TestANA03_ChainsThatRefuseNothing(t *testing.T) {
	assert.Empty(t, scan(t, map[string]string{"app.js": "const { check } = require('express-validator');\n" +
		"app.post('/x', [check('a').notEmpty()], (req, res) => save());"}), "nobody reads the result")
	assert.Empty(t, scan(t, map[string]string{"app.js": "const { check } = require('./mine');\n// validationResult\n" +
		"app.post('/x', [check('a').notEmpty()], (req, res) => save());"}), "another check")
	assert.Empty(t, scan(t, map[string]string{"app.js": "const { check, validationResult } = " +
		"require('express-validator');\napp.post('/x', [check('a').not().isEmail(), check('b.*').notEmpty()], " +
		"(req, res) => save());"}), "denied, or of a list")
}

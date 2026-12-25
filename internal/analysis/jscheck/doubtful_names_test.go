package jscheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-ANA-04.1: a name that only has the letters of an error or of "ok", and a flag of an error that is taken back, are
// no refusal.
func TestANA03_NamesThatAreNoError(t *testing.T) {
	for name, code := range map[string]string{
		"referrer":       "let referrer;\nif (!req.body.a) { referrer = '/'; }\nsave(referrer);",
		"preferred":      "if (!req.body.a) { user.preferred = 'none'; }\nsave();",
		"override":       "if (!req.body.a) { return res.json({ override: 1 }); }\nsave();",
		"facebook":       "if (!req.body.a) { user.facebook = false; }\nsave();",
		"webhook":        "if (!req.body.a) { return res.json({ webhook: false }); }\nsave();",
		"not invalid":    "let invalid = true;\nif (req.body.a.length > 3) { invalid = false; }\nsave(invalid);",
		"answered valid": "if (req.body.a.length > 3) { return res.json({ invalid: false }); }\nsave();",
	} {
		assert.Empty(t, handler(t, code), name)
	}
	for name, code := range map[string]string{
		"err":     "let err;\nif (!req.body.a) { err = 'No'; }",
		"nameErr": "if (!req.body.a) { nameErr = 'No'; }",
		"isOk":    "if (!req.body.a) { isOk = false; }",
		"ok":      "if (!req.body.a) return res.json({ ok: false });",
		"valid":   "if (!req.body.a) return res.json({ isValid: false });",
	} {
		assert.Equal(t, []string{"a required"}, handler(t, code), name)
	}
}

// CA-ANA-04.1: a value that chooses the next page is no error, although it is empty at the start.
func TestANA03_ValueThatChoosesAPage(t *testing.T) {
	const step = "(d) => {\n  let step = '';\n  if (!d.a) step = '/address';\n  return step;\n}"
	assert.Empty(t, validated(t, step, "const to = validate(req.body);\nif (to) return res.redirect(to);\nsave();"))
	assert.Equal(t, []string{"a required"}, validated(t, step,
		"const to = validate(req.body);\nif (to) return res.status(400).end();"))
	assert.Equal(t, []string{"a required"}, validated(t, step,
		"const error = validate(req.body);\nif (error) return res.redirect(error);"))
}

// CA-ANA-04.1: an authentication after an INSERT only starts the session of who signed up.
func TestANA03_SessionAfterAnInsert(t *testing.T) {
	const use = local + "passport.use(new LocalStrategy((username, password, done) => {}));\n"
	assert.Empty(t, scan(t, map[string]string{"app.js": use + "app.post('/x', async (req, res, next) => {\n" +
		"  await db.query('INSERT INTO users VALUES (?)', [req.body.name]);\n" +
		"  passport.authenticate('local')(req, res, next);\n});\n"}))
}

// CA-ANA-04.1: an answer without an error to a long text is how the form goes on, not its limit.
func TestANA03_AnswerToALongText(t *testing.T) {
	assert.Empty(t, handler(t, "if (req.body.a.length > 3) return res.json(find(req.body.a));\nsave();"))
	assert.Equal(t, []string{"a maxLength 3"},
		handler(t, "if (req.body.a.length > 3) return res.send('Too long');\nsave();"))
}

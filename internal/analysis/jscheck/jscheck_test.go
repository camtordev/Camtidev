package jscheck_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/jscheck"
)

// scan returns "<field> <rule> <value>" for each rule of a project, and "<METHOD> <uri>" for each route with some.
func scan(t *testing.T, files map[string]string) []string {
	t.Helper()
	dir := t.TempDir()
	for rel, code := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(code), 0o600))
	}
	claims, err := jscheck.Scan(context.Background(), dir, ".")
	require.NoError(t, err)
	var out []string
	for _, c := range claims {
		rest, isField := strings.CutPrefix(c.Subject, "field:")
		if !isField {
			assert.NotContains(t, c.Value, ".", "a scope has no dot")
			out = append(out, strings.TrimPrefix(c.Subject, "route:"))
			continue
		}
		_, name, _ := strings.Cut(rest, ".")
		out = append(out, strings.TrimSpace(name+" "+strings.TrimPrefix(c.Predicate, "rule:")+" "+c.Value))
	}
	return out
}

// handler returns the rules of the body of the handler of POST /x, without its route.
func handler(t *testing.T, code string) []string {
	t.Helper()
	got := scan(t, map[string]string{"app.js": "app.post('/x', async (req, res, next) => {\n" + code + "\n});\n"})
	if len(got) == 0 {
		return got
	}
	assert.Equal(t, "POST /x", got[len(got)-1])
	return got[:len(got)-1]
}

// HU-ANA-03: what a handler checks by hand is a rule of the form that its route gets.
func TestANA03_ChecksOfAHandler(t *testing.T) {
	const bad = " return res.status(400).json({ msg: 'Bad' });"
	for name, c := range map[string]struct {
		code string
		want []string
	}{
		"any of several": {"const { name, email } = req.body;\nif (!name || !email) return res.redirect('/x');",
			[]string{"name required", "email required"}},
		"answer to several": {"if (!req.body.a || req.body.b === '') { return res.send('Fill it'); }",
			[]string{"a required", "b required"}},
		"list of errors": {"const errors = [];\nconst name = req.body.name.trim();\n" +
			"if (!name) errors.push('Name');\n" +
			"if (name.length > 20) { errors.push('Long'); }", []string{"name required", "name maxLength 20"}},
		"length": {"const b = req.body;\nif (b.pass.length < 8)" + bad, []string{"pass minLength 8"}},
		"length, the other way": {"const MIN = 8;\nif (MIN > req.body.pass.length)" + bad,
			[]string{"pass minLength 8"}},
		"no length": {"if (!req.body.a.length)" + bad, []string{"a required"}},
		"repeated": {"if (req.body.email !== req.body['confirm-email']) { " +
			"req.flash('error', 'x'); res.redirect('/y') }",
			[]string{"confirm-email custom equalTo:email"}},
		"signs of an email": {"const { a, b, c } = req.body;\nif (!a.includes('@'))" + bad +
			"\nif (b.indexOf('@') === -1)" + bad + "\n" +
			"if (!/^\\S+@\\S+\\.\\S+$/i.test(c)) return next(new Error('c'));",
			[]string{"a email", "b email", "c email"}},
		"pattern": {"const code = /^[A-Z]+$/;\nif (!code.test(req.body.a) || !req.body.b.match(/^\\d{4}$/))" + bad,
			[]string{"a pattern ^[A-Z]+$", "b pattern ^\\d{4}$"}},
		"blank": {"if (req.body.a.match(/^\\s*$/))" + bad, []string{"a required"}},
		"library": {"if (!validator.isEmail(req.body.a)) errors.push('a');\n" +
			"if (!validator.isLength(req.body.b, { min: 2, max: 9 })) errors.push('b');\n" +
			"if (validator.isEmpty(req.body.c)) errors.push('c');",
			[]string{"a email", "b minLength 2", "b maxLength 9", "c required"}},
		"accepted first": {"const { a } = req.body;\nif (a.length >= 6) { save(a); res.redirect('/ok'); } else {\n" +
			"res.render('x', { error: 'Short' }); }", []string{"a minLength 6"}},
		"refused at the end": {"if (req.body.a.length > 5) { save(); return res.redirect('/ok'); }\n" +
			"res.render('x', { error: 'Short' });", []string{"a minLength 6"}},
		"in the else": {"if (errors.length) { res.render('x', { errors }); } else {\n" +
			"if (!req.body.a) { return res.redirect('back'); } }", []string{"a required"}},
		"optional": {"const { phone } = req.body;\nif (phone) { if (phone.length < 9)" + bad + " }",
			[]string{"phone minLength 9"}},
		"changed before": {"let { email } = req.body;\nemail = email.trim().toLowerCase();\n" +
			"if (!email) throw new Error('x');",
			[]string{"email required"}},
		"a condition with a name": {"const { a, b } = req.body;\nconst ready = a && b;\nif (!ready)" + bad,
			[]string{"a required", "b required"}},
		"inside an object": {"const { user } = req.body;\nif (!user)" + bad + "\nif (!user.a || !user.id)" + bad,
			[]string{"a required"}},
		"thrown and caught": {"try { if (!req.body.a) { throw new Error('a'); } } catch (e) { next(e); }",
			[]string{"a required"}},
	} {
		assert.Equal(t, c.want, handler(t, c.code), name)
	}
}

// HU-ANA-03: a value that is found and refused with an error must be new.
func TestANA03_UniqueValues(t *testing.T) {
	const taken = " return res.status(409).json({ error: 'Taken' });"
	for name, code := range map[string]string{
		"found":   "const { email } = req.body;\nconst u = await User.findOne({ email });\nif (u)" + taken,
		"where":   "const u = await User.findOne({ where: { email: req.body.email } });\nif (u !== null)" + taken,
		"exists":  "if (await User.exists({ email: { $eq: req.body.email } }))" + taken,
		"counted": "const n = await User.countDocuments({ email: req.body.email });\nif (n > 0)" + taken,
		"list":    "const all = await User.find({ email: req.body.email }).lean();\nif (all.length)" + taken,
		"callback": "User.findOne({ email: req.body.email }, (err, u) => { if (err) return next(err); " +
			"if (u)" + taken + " });",
		"promise": "User.findOne({ email: req.body.email }).then(u => { if (u) {" + taken + " } });",
		"sql": "const [r] = await db.query('SELECT * FROM users WHERE email = ?', [req.body.email]);\n" +
			"if (r[0])" + taken,
		"sql, rows": "const r = await db.query('select id from u where email = $1', [req.body.email]);\n" +
			"if (r.rows.length > 0)" + taken,
		"by name": "const u = await User.findByEmail(req.body.email);\nif (u)" + taken,
		"other": "const u = await User.findOne({ email: req.body.email });\nif (u && u.id !== req.user.id)" +
			taken,
		"declared before": "let u;\ntry { u = await User.findOne({ email: req.body.email }); } " +
			"catch (e) { return next(e); }\n" +
			"if (u)" + taken,
		"accepted first": "let u = await User.findOne({ email: req.body.email });\nif (!u) { " +
			"u = await User.create(req.body); return res.redirect('/'); } else { req.flash('error', 'x'); " +
			"return res.redirect('back'); }",
	} {
		assert.Equal(t, []string{"email unique"}, handler(t, code), name)
	}
	assert.Empty(t, handler(t, "const find = async (a, b) => { const u = await User.findOne({ a });\n"+
		"if (!same(u, b)) return null; return u; };\n"+
		"if (await find(req.body.a, req.body.b))"+taken), "found with two values")
	assert.Equal(t, []string{"a unique", "b unique"}, handler(t, "const { a, b } = req.body;\n"+
		"const u = await User.findOne({ $or: [{ a }, { b }] });\nif (u)"+taken))
}

// CA-ANA-04.1: what the code leaves in doubt is not claimed.
func TestANA03_DoubtfulChecks(t *testing.T) {
	const bad = " return res.status(400).end();"
	for name, code := range map[string]string{
		"no refusal":              "if (!req.body.a) { console.log('none'); }",
		"another way of using it": "if (!req.body.remember) return res.redirect('/home');",
		"a middleware":            "if (!req.body.a) return next();",
		"both must fail":          "if (!req.body.a && !req.body.b)" + bad,
		"one is enough":           "if (req.body.a || req.user) { save(); } else {" + bad + " }",
		"another condition":       "if (req.user) { if (!req.body.a)" + bad + " }",
		"after another way": "if (req.body.link) { try { return res.redirect('/'); } catch (e) { next(e); } }\n" +
			"if (!req.body.a)" + bad,
		"two forms":            "if (req.body.a.length < 3)" + bad + "\nif (req.body.a.length < 8)" + bad,
		"not a field":          "const { a } = req.query;\nif (!a)" + bad,
		"two objects":          "const { user, shop } = req.body;\nif (!user.a || !shop.a)" + bad,
		"an object":            "if (!req.body.user)" + bad + "\nif (!req.body.user.id)" + bad,
		"other fields":         "if (req.body.from !== req.body.to)" + bad,
		"must be different":    "if (req.body.password === req.body.password2)" + bad,
		"options of a pattern": "if (!/^[a-z]+$/i.test(req.body.a))" + bad,
		"a forbidden pattern":  "if (/[0-9]/.test(req.body.a))" + bad,
		"a changed value":      "let { a } = req.body;\na = await bcrypt.hash(a, 10);\nif (a.length < 60)" + bad,
		"a value of a branch":  "let a = req.body.a;\nif (x) { a = req.body.b; }\nif (!a)" + bad,
		"the name of another":  "const { a } = req.body;\nlist.forEach((a) => { if (!a)" + bad + " });",
		"swallowed":            "try { if (!req.body.a) throw new Error('a'); } catch (e) { x = 1; }",
		"it went well": "if (req.body.a.length < 3) { req.flash('success', 'ok'); " +
			"return res.redirect('back'); }",
		"login": "const u = await User.findOne({ email: req.body.email });\nif (!u)" + bad +
			"\nif (!(await bcrypt.compare(req.body.password, u.password)))" + bad,
		"found and answered": "const u = await User.findOne({ email: req.body.email });\n" +
			"if (u) return res.redirect('/login');",
		"found with several": "const u = await User.findOne({ name: req.body.a, date: req.body.b });\nif (u)" + bad,
		"found and banned":   "const u = await Banned.findOne({ email: req.body.email });\nif (u)" + bad,
		"one of two answers": "if (req.body.a.length > 5) return res.redirect('/a');\nres.redirect('/b');",
		"unknown function":   "if (!allowed(req.body.a))" + bad,
		"undefined":          "if (typeof req.body.a === 'undefined')" + bad,
	} {
		assert.Empty(t, handler(t, code), name)
	}
}

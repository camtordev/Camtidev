package jscheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	local  = "const LocalStrategy = require('passport-local').Strategy;\n"
	routes = "app.post('/signup', passport.authenticate('local-signup', { failureRedirect: '/signup' }));\n"
)

// strategy returns the rules of a sign up whose strategy has a body.
func strategy(t *testing.T, code string) []string {
	t.Helper()
	return scan(t, map[string]string{"app.js": "require('./passport')(passport);\n" + routes,
		"passport.js": local + "module.exports = (passport) => {\n" +
			"  passport.use('local-signup', new LocalStrategy({\n" +
			"    usernameField: 'email', passwordField: 'pass', passReqToCallback: true },\n" +
			"  async (req, email, password, done) => {\n" + code + "\n}));\n};\n"})
}

// HU-ANA-03: the strategy of passport-local that a route uses checks its form (bestbags-nodejs-ecommerce).
func TestANA03_StrategyOfPassport(t *testing.T) {
	base := []string{"email required", "pass required"}
	for name, c := range map[string]struct {
		code string
		want []string
	}{
		"message": {"try {\n const user = await User.findOne({ email: email });\n if (user) {\n" +
			" return done(null, false, { message: 'Taken' }); }\n if (password != req.body.pass2) {\n" +
			" return done(null, false, { message: 'Match' }); }\n return done(null, new User());\n" +
			"} catch (e) { return done(e); }", []string{"email unique", "pass2 custom equalTo:pass"}},
		"flash": {"process.nextTick(() => {\n User.findOne({ 'local.email': email }, (err, user) => {\n" +
			" if (err) return done(err);\n if (user) {\n return done(null, false, req.flash('msg', 'Taken')); " +
			"} else {\n" +
			" if (password.length < 8) return done(null, false);\n return done(null, new User()); } }); });",
			[]string{"email unique", "pass minLength 8"}},
		"login": {"const user = await User.findOne({ email });\n" +
			"if (!user) return done(null, false, { message: 'No' });\n" +
			"if (!(await bcrypt.compare(password, user.password))) return done(null, false, { message: 'No' });\n" +
			"return done(null, user);", nil},
		"login, the other way": {"const user = await User.findOne({ email });\n" +
			"if (user) { return done(null, user); }\n" +
			"return done(null, false, { message: 'No' });", nil},
		"found without message": {"const user = await User.findOne({ email });\n" +
			"if (user) return done(null, false);\n" +
			"return done(null, true);", nil},
		"found twice": {"const a = await User.findOne({ email });\n" +
			"if (!a) return done(null, false, { message: 'No' });\n" +
			"const b = await Locked.findOne({ email });\nif (b) return done(null, false, { message: 'Wait' });", nil},
	} {
		want := append(append([]string{}, base...), c.want...)
		assert.Equal(t, append(want, "POST /signup"), strategy(t, c.code), name)
	}
}

// HU-ANA-03: a strategy without a name is the local one, and its fields are username and password; the library asks
// for both.
func TestANA03_StrategyWithoutName(t *testing.T) {
	const use = "passport.use(new LocalStrategy(check));\nfunction check(username, password, done) {\n" +
		"  if (password.length < 4) return done(null, false, { message: 'Short' });\n}\n"
	const handler = "app.post('/login', (req, res, next) => {\n" +
		"  passport.authenticate('local', {})(req, res, next);\n});\n"
	want := []string{"username required", "password required", "password minLength 4", "POST /login"}
	assert.Equal(t, want, scan(t, map[string]string{"app.js": local + use + handler}))
	assert.Equal(t, want, scan(t, map[string]string{"app.ts": "import { Strategy } from 'passport-local';\n" +
		"passport.use(new Strategy(check));\nfunction check(username: string, password: string, done: Done) {\n" +
		"  if (password.length < 4) return done(null, false, { message: 'Short' });\n}\n" + handler}))

	for name, code := range map[string]string{
		"another library": "const LocalStrategy = require('passport-http').BasicStrategy;\n" + use + handler,
		"two of a name":   local + use + "passport.use(new LocalStrategy(other));\n" + handler,
		"another name":    local + use + "app.post('/login', passport.authenticate('jwt'));\n",
		"unknown options": local + "passport.use(new LocalStrategy(options, check));\n" + handler,
		"after it is stored": local + use + "app.post('/x', async (req, res, next) => {\n" +
			"  await User.create(req.body);\n" +
			"  passport.authenticate('local')(req, res, next);\n});\n",
	} {
		assert.Empty(t, scan(t, map[string]string{"app.js": code}), name)
	}
}

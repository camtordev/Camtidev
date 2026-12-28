package seed

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// hashMark starts the line with the password as the application keeps it.
const hashMark = "bunji-hash "

// hasher is how the code of a project keeps a password: a program that its own container runs with its own library.
type hasher struct {
	ext     string
	shows   *regexp.Regexp
	command []string
}

const (
	nodeHash = `for (const n of ['bcryptjs', 'bcrypt']) { try { const b = require(n); ` +
		`console.log('` + hashMark + `' + b.hashSync(process.env.BUNJI_PASSWORD, 10)); break } catch (e) {} }`
	werkzeugHash = `import os; from werkzeug.security import generate_password_hash as g; ` +
		`print("` + hashMark + `" + g(os.environ["BUNJI_PASSWORD"]))`
	bcryptHash = `import os, bcrypt; ` +
		`print("` + hashMark + `" + bcrypt.hashpw(os.environ["BUNJI_PASSWORD"].encode(), bcrypt.gensalt(10)).decode())`
)

func phpHash(expression string) []string {
	return []string{"php", "-r", `$p = getenv("BUNJI_PASSWORD"); echo "` + hashMark + `", ` + expression + `, "\n";`}
}

func pythonHash(script string) []string {
	return []string{"sh", "-c", inVenv + `python -c "$0"`, script}
}

// plainHash is the expression of PHP that hashes a password and nothing else: with a salt, the user could not sign in.
func plainHash(function string) string {
	return `(?i)\b` + function + `\s*\(\s*\$(?:\w*pass\w*|_(?:POST|REQUEST)\[['"][\w-]*pass[\w-]*['"]\])\s*\)`
}

// djangoHash asks Django itself, which reads in its settings how to do it.
var djangoHash = []string{"sh", "-c", inManageDir + `python manage.py shell -c "$0"`, `import os; ` +
	`from django.contrib.auth.hashers import make_password as g; ` +
	`print("` + hashMark + `" + g(os.environ["BUNJI_PASSWORD"]))`}

// railsHash runs inside the application, since Devise adds to the password a text of its settings (the pepper).
var railsHash = []string{"sh", "-c", `bundle exec rails runner "$0"`, `p = ENV["BUNJI_PASSWORD"]; ` +
	`h = defined?(Devise::Encryptor) ? Devise::Encryptor.digest(Devise, p) : BCrypt::Password.create(p); ` +
	`puts "` + hashMark + `#{h}"`}

// asItIs is for the applications that keep the password as the user writes it.
var asItIs = []string{"sh", "-c", `echo "` + hashMark + `$BUNJI_PASSWORD"`}

// argonHash asks each of the libraries of Node for the hash of Argon2, until one is there.
const argonHash = `(async () => { const p = process.env.BUNJI_PASSWORD; const say = (h) => { console.log('` + hashMark +
	`' + h); process.exit(0); }; for (const n of ['argon2', '@node-rs/argon2']) { try { const m = await import(n); ` +
	`const a = m.default && m.default.hash ? m.default : m; say(await a.hash(p)); } catch (e) {} } ` +
	`try { const o = await import('oslo/password'); say(await new o.Argon2id().hash(p)); } catch (e) {} })()`

// betterAuthHash asks better-auth itself, which keeps the password in its own way (scrypt) in the table of accounts.
const betterAuthHash = `import('better-auth/crypto').then(async (m) => { console.log('` + hashMark +
	`' + await m.hashPassword(process.env.BUNJI_PASSWORD)); })`

var betterAuth = regexp.MustCompile(`(?:\bfrom|\brequire\()\s*['"]better-auth(?:/[\w/-]+)?['"]`)

var nodeArgon = regexp.MustCompile(`(?:\bfrom|\brequire\()\s*['"](?:argon2|@node-rs/argon2|oslo/password)['"]`)

// hashers are tried in order: the strongest way of a language first, since an old one is also used for other things.
var hashers = []hasher{
	// The encoders of Spring are not in a program that the container runs alone (springhash.go).
	{".java", regexp.MustCompile(`\b(?:BCrypt|Argon2|Pbkdf2|SCrypt)PasswordEncoder\b|\bBCrypt\.checkpw\b`), nil},
	{".json", regexp.MustCompile(`"better-auth"\s*:\s*"[\^~>=]*\d`), []string{"node", "-e", betterAuthHash}},
	{".ts", betterAuth, []string{"node", "-e", betterAuthHash}},
	{".js", betterAuth, []string{"node", "-e", betterAuthHash}},
	{".ts", nodeArgon, []string{"node", "-e", argonHash}},
	{".js", nodeArgon, []string{"node", "-e", argonHash}},
	{".ts", regexp.MustCompile(`(?:\bfrom|\brequire\()\s*['"]bcrypt(?:js)?['"]`), []string{"node", "-e", nodeHash}},
	{".js", regexp.MustCompile(`\bfrom\s*['"]bcrypt(?:js)?['"]`), []string{"node", "-e", nodeHash}},
	{".js", regexp.MustCompile(`require\(\s*['"]bcrypt(?:js)?['"]`), []string{"node", "-e", nodeHash}},
	{".rb", regexp.MustCompile(`:database_authenticatable\b|(?m)^\s*has_secure_password\b`), railsHash},
	{".php", regexp.MustCompile(`\bpassword_verify\s*\(`), phpHash(`password_hash($p, PASSWORD_BCRYPT)`)},
	{".php", regexp.MustCompile(plainHash("md5")),
		phpHash(`md5($p)`)},
	{".php", regexp.MustCompile(plainHash("sha1")),
		phpHash(`sha1($p)`)},
	{".py", regexp.MustCompile(`from werkzeug\.security import[^\n]*check_password_hash`), pythonHash(werkzeugHash)},
	{".py", regexp.MustCompile(`flask_bcrypt|\bbcrypt\.checkpw\b`), pythonHash(bcryptHash)},
	{".py", regexp.MustCompile(`from django\.contrib\.auth\.hashers import[^\n]*check_password`), djangoHash},
	{".py", regexp.MustCompile(`\.password\s*[!=]=\s*\w*pass|\w*pass\w*\s*[!=]=\s*\w+\.password\b|` +
		`\.(?:get|filter)\([^)\n]*\bpassword\s*=\s*\w*pass`), asItIs},
	{".js", regexp.MustCompile(`\.password\s*[!=]==?\s*(?:req\.body\.)?\w*[pP]ass`), asItIs},
	{".java", regexp.MustCompile(`(?i)\bpassword\s*=\s*(?::\w*pass|\?)|\bfindBy\w+AndPassword\s*\(|` +
		`\bgetPassword\(\)\s*\.equals\(`), asItIs},
	{".php", regexp.MustCompile(`(?i)\bpass(?:word|wd)?\s*=\s*'\s*(?:["']\s*\.\s*)?\{?\$\w*pass`), asItIs},
}

// hasherOf returns how the code at dir keeps the passwords, or nil when it does not show it.
func hasherOf(dir string) []string {
	best := len(hashers)
	eachSource(dir, func(ext string, read func() []byte) {
		for i, h := range hashers[:best] {
			if ext == h.ext && h.shows.Match(read()) {
				best = i
				break
			}
		}
	})
	if best == len(hashers) {
		return nil
	}
	return hashers[best].command
}

// eachSource visits the files of the code at dir, without its packages. A file that cannot be read says nothing.
func eachSource(dir string, visit func(ext string, read func() []byte)) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if d == nil || err != nil {
			return filepath.SkipDir
		}
		if d.IsDir() {
			if slices.Contains([]string{"node_modules", "vendor", ".git", "venv", ".venv"}, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		visit(filepath.Ext(p), func() []byte {
			src, _ := os.ReadFile(p)
			return src
		})
		return nil
	})
}

// takeUser puts a test user in a generated row of the table of the users, for the applications that have no command to
// create one, and reports whether it could (wde-online-shop).
func (p *Preparer) takeUser(ctx context.Context, in Input, rep *Report, u UserRecord, at int) bool {
	if rep.Synthetic == nil || len(rep.Synthetic.Tables) == 0 {
		return false
	}
	hash := p.hashOf(ctx, in, u)
	if hash == "" {
		return false
	}
	cfg, ok := filledDatabase(ctx, in, rep)
	if !ok {
		return false
	}
	table, err := synth.TakeUser(ctx, cfg, rep.Synthetic.Tables,
		synth.User{Login: u.Login, Password: hash, Role: u.Role, Words: roleWords(in.SrcDir)}, at)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "test user not written", "login", u.Login, "error", err)
	}
	if err != nil || table == "" {
		return false
	}
	p.deps.Logger.InfoContext(ctx, "test user in a generated row", "table", table, "role", u.Role, "login", u.Login)
	p.giveRole(ctx, in, rep, u)
	return true
}

// hashOf returns the password of a test user as the application keeps it, or "" when its code does not show how.
func (p *Preparer) hashOf(ctx context.Context, in Input, u UserRecord) string {
	command := hasherOf(in.SrcDir)
	if command == nil {
		command = springHasher(in.SrcDir)
	}
	if command == nil {
		return ""
	}
	env := map[string]string{"BUNJI_PASSWORD": u.Password}
	out, err := in.System.Exec(ctx, in.System.WebComponent(), env, command...)
	_, hash, found := strings.Cut(out, hashMark)
	if err != nil || !found {
		p.deps.Logger.WarnContext(ctx, "the application did not give the hash of a password", "login", u.Login)
		return ""
	}
	hash, _, _ = strings.Cut(hash, "\n")
	return strings.TrimSpace(hash)
}

// filledDatabase returns the database that fillTables filled.
func filledDatabase(ctx context.Context, in Input, rep *Report) (synth.Config, bool) {
	if rep.SQLite != nil {
		target, err := locateSQLite(ctx, in.System)
		return synth.Config{Engine: synth.EngineSQLite, Database: sandbox.DBName, Runner: target.runner}, err == nil
	}
	if in.Database == nil {
		return synth.Config{}, false
	}
	return synth.Config{Engine: in.Database.Engine, Database: in.Database.name(),
		Runner: dbRunner{sys: in.System, db: *in.Database}}, true
}

// ownUsers matches a model of Django that keeps users apart from the ones of the framework.
var ownUsers = regexp.MustCompile(`(?m)^class \w*(?:User|Customer|Account|Member|Client|Student|Regist(?:er|ration))` +
	`\w*\((?:models\.)?Model\):(?:\n+[ \t]+[^\n]*)*?\n+[ \t]+password\s*=`)

// hasOwnUsers reports whether a Django project signs in with a model of its own, so the user of the framework that its
// command creates is not enough (The Story Vault).
func hasOwnUsers(dir string) bool {
	found := false
	eachSource(dir, func(ext string, read func() []byte) {
		found = found || ext == ".py" && ownUsers.Match(read())
	})
	return found
}

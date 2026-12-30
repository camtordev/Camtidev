package sandbox

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// appKeys are application keys that always get a new random value (CA-EJE-06.1).
var appKeys = []string{"APP_KEY", "APP_SECRET", "SECRET_KEY", "SECRET_KEY_BASE", "JWT_SECRET", "SESSION_SECRET"}

// secretName matches variables that hold a secret; an empty one gets a random value.
var secretName = regexp.MustCompile(`(?i)(SECRET|PASSWORD|TOKEN|SALT|PRIVATE_KEY|_KEY$)`)

// EnvInput is what GenerateEnv combines, from lowest to highest precedence.
type EnvInput struct {
	// Example holds the variables of .env.example.
	Example []Var
	// Required holds the variables the code reads without a default (RequiredVars). Unlike those of Example, one
	// left without a value is not set, so the application names it in its own error.
	Required []Var
	// Language of the component, e.g. php or java.
	Language string
	// Port is the port the component must listen on.
	Port int
	// Recipe gives the database and mail services of the sandbox.
	Recipe recipe.Recipe
	// Config holds the non-secret variables of config.yml.
	Config map[string]string
	// Component holds the variables of the component in the recipe: dev edits and answers.
	Component map[string]string
}

// Env is a generated environment.
type Env struct {
	// Vars are the variables of the component.
	Vars map[string]string
	// Generated lists the variables that got a new random value, sorted.
	Generated []string
	// Missing lists the variables of .env.example, or required by the code, still without a value, sorted.
	Missing []string
}

// GenerateEnv builds the environment of a component from .env.example: sandbox database
// credentials, new application keys from random (crypto/rand in production) and mail pointing to the
// catcher (CA-EJE-06.1). Variables of config.yml and of the recipe win, except the connection to the database,
// which is always the sandbox one (CA-DAT-01.3).
func GenerateEnv(in EnvInput, random io.Reader) (Env, error) {
	vars := map[string]string{}
	for _, v := range in.Example {
		vars[v.Key] = v.Value
	}
	unset := map[string]bool{}
	for _, v := range in.Required {
		if !has(vars, v.Key) {
			vars[v.Key], unset[v.Key] = v.Value, true
		}
	}
	env := Env{Vars: vars}
	fresh, err := env.secrets(random)
	if err != nil {
		return Env{}, err
	}
	if _, ok := serviceOf(in.Recipe, recipe.KindMail); ok {
		mailVars(vars, in.Language)
	}
	simulatedVars(vars, in.Recipe)
	allowLocalHost(vars)
	if in.Language == "python" {
		setIfPresent(vars, flaskServerName, "SERVER_NAME")
	}
	// Laravel writes its errors to a file of the container; in the log of the container they explain a failure.
	setIfPresent(vars, "stderr", "LOG_CHANNEL")
	if in.Language == "php" && has(vars, "APP_KEY") {
		vars["APP_CONFIG_CACHE"] = laravelConfigCache
	}
	if in.Port > 0 {
		vars["PORT"] = strconv.Itoa(in.Port)
	}
	nextAuthVars(vars, in.Port)
	maps.Copy(vars, in.Config)
	maps.Copy(vars, in.Component)
	// The connection to the database is forced last: nothing in the project, in config.yml or in the recipe may
	// point the application to another database (CA-DAT-01.3).
	if db, ok := serviceOf(in.Recipe, recipe.KindDatabase); ok {
		databaseVars(vars, db, in.Language)
		addressVars(vars, db, in.Required, in.Language)
	}
	mongoVars(vars, in.Recipe)
	redisVars(vars, in.Recipe, in.Language)
	names := slices.Sorted(maps.Keys(vars))
	env.finish(in.Required, unset, fresh)
	env.withoutRedisPassword(in.Recipe, in.Language, names)
	return env, nil
}

// finish lists what was generated and what is still missing. A variable of required without a value is not set, and
// is only missing when the code cannot do without it.
func (e *Env) finish(required []Var, unset map[string]bool, fresh map[string]string) {
	optional := map[string]bool{}
	for _, v := range required {
		optional[v.Key] = v.Optional && unset[v.Key]
	}
	for _, k := range slices.Sorted(maps.Keys(e.Vars)) {
		v := e.Vars[k]
		if v == "" && !optional[k] {
			e.Missing = append(e.Missing, k)
		}
		if v == "" && unset[k] {
			delete(e.Vars, k)
			continue
		}
		if made, ok := fresh[k]; ok && v == made {
			e.Generated = append(e.Generated, k)
		}
	}
}

// flaskServerName is the name of the site for a Flask application that asks for one, such as flasky. Without a dot,
// Flask gives its session cookie no domain, so the cookie works at whatever address the sandbox is opened.
const flaskServerName = "localhost"

// allowLocalHost lets the sandbox in where the example only has the domains of the author: the application is opened at
// 127.0.0.1 (D-18), and Django answers 400 to any host outside its list.
func allowLocalHost(vars map[string]string) {
	for k, v := range vars {
		if !strings.HasSuffix(k, "ALLOWED_HOSTS") || strings.Contains(v, "127.0.0.1") || strings.Contains(v, "*") {
			continue
		}
		v = strings.TrimSpace(v)
		switch {
		case v == "":
			vars[k] = "127.0.0.1"
		case strings.HasPrefix(v, "["):
			vars[k] = `["127.0.0.1", ` + strings.TrimPrefix(v, "[")
		case strings.Contains(v, " ") && !strings.Contains(v, ","):
			vars[k] = v + " 127.0.0.1"
		default:
			vars[k] = v + ",127.0.0.1"
		}
	}
}

// laravelConfigCache is where Laravel keeps its cached configuration in the sandbox. The build of Railpack caches it
// before the variables of the sandbox exist, and an application that finds that cache reads none of them: it looks for
// its database at 127.0.0.1. With another path it ignores that one and writes its own when it starts.
const laravelConfigCache = "/tmp/bunji-laravel-config.php"

// secrets gives a random value to the application keys and the empty secrets, and returns them.
func (e *Env) secrets(random io.Reader) (map[string]string, error) {
	fresh := map[string]string{}
	for _, k := range slices.Sorted(maps.Keys(e.Vars)) {
		isAppKey := slices.Contains(appKeys, k)
		if !isAppKey && (e.Vars[k] != "" || !secretName.MatchString(k)) {
			continue
		}
		buf := make([]byte, 32)
		if _, err := io.ReadFull(random, buf); err != nil {
			return nil, fmt.Errorf("sandbox: random key: %w", err)
		}
		if k == "APP_KEY" {
			e.Vars[k] = "base64:" + base64.StdEncoding.EncodeToString(buf)
		} else if isAppKey {
			e.Vars[k] = hex.EncodeToString(buf)
		} else {
			e.Vars[k] = digits(buf)
		}
		fresh[k] = e.Vars[k]
	}
	return fresh, nil
}

// digits writes each byte as two decimal digits. The secret of an external service is a number for some applications,
// which read it as int(API_KEY), and a hexadecimal text for others: this is both.
func digits(random []byte) string {
	var b strings.Builder
	for _, x := range random {
		fmt.Fprintf(&b, "%02d", x%100)
	}
	return b.String()
}

func databaseVars(vars map[string]string, db recipe.Service, language string) {
	port := strconv.Itoa(db.Port)
	scheme, laravel, jdbc := "mysql", "mysql", "mysql"
	if db.Engine == EnginePostgres {
		scheme, laravel, jdbc = "postgresql", "pgsql", "postgresql"
	}
	set := map[string]string{
		"DB_HOST": db.Name, "DB_PORT": port, "DB_DATABASE": DBName, "DB_USERNAME": DBUser, "DB_PASSWORD": DBPassword,
	}
	if language == "php" || has(vars, "DB_CONNECTION") {
		set["DB_CONNECTION"] = laravel
	}
	if language == "ruby" { // Rails puts it before config/database.yml, and names the driver of MySQL
		vars["DATABASE_URL"] = ""
		if db.Engine == EngineMySQL {
			scheme = "mysql2"
		}
	}
	if has(vars, "DATABASE_URL") {
		set["DATABASE_URL"] = fmt.Sprintf("%s://%s:%s@%s:%s/%s", scheme, DBUser, DBPassword, db.Name, port, DBName)
	}
	if language == "java" {
		set["SPRING_DATASOURCE_URL"] = fmt.Sprintf("jdbc:%s://%s:%s/%s", jdbc, db.Name, port, DBName)
		set["SPRING_DATASOURCE_USERNAME"] = DBUser
		set["SPRING_DATASOURCE_PASSWORD"] = DBPassword
	}
	for k := range vars {
		if m := databaseName.FindStringSubmatch(k); m != nil && set[k] == "" && !otherStore.MatchString(k) {
			set[k] = map[string]string{"HOST": db.Name, "PORT": port, "NAME": DBName, "USER": DBUser,
				"PASS": DBPassword}[databaseParts[m[1]]]
		}
	}
	maps.Copy(vars, set)
}

// databaseAddress matches the address of a SQL database: postgresql+psycopg2://...
var databaseAddress = regexp.MustCompile(`^(postgres(?:ql)?|mysql2?|mariadb)(\+\w+)?://`)

// addressVars points to the database of the sandbox the variables that have an address of one, whatever their name: the
// ones that the project declares as such, and the ones whose example is one of the same engine.
func addressVars(vars map[string]string, db recipe.Service, required []Var, language string) {
	address := func(scheme string) string {
		return fmt.Sprintf("%s://%s:%s@%s:%d/%s", scheme, DBUser, DBPassword, db.Name, db.Port, DBName)
	}
	for k, v := range vars {
		m := databaseAddress.FindStringSubmatch(v)
		if m == nil || otherStore.MatchString(k) {
			continue
		}
		if strings.HasPrefix(m[1], "postgres") == (db.Engine == EnginePostgres) {
			vars[k] = address(m[1] + m[2])
		}
	}
	parts := map[string]string{"NAME": DBName, "USER": DBUser, "PASSWORD": DBPassword, "HOST": db.Name,
		"PORT": strconv.Itoa(db.Port)}
	for _, v := range required {
		if v.Part != "" {
			vars[v.Key] = parts[v.Part]
		}
		if v.Address && language == "java" { // JDBC takes the user and the password apart
			vars[v.Key] = vars["SPRING_DATASOURCE_URL"]
		} else if v.Address {
			scheme := map[bool]string{true: "postgresql", false: "mysql"}[db.Engine == EnginePostgres]
			if language == "ruby" && scheme == "mysql" {
				scheme = "mysql2" // Rails names its driver
			}
			vars[v.Key] = address(scheme)
		}
	}
}

// databaseName matches the other names of the parts of an address: POSTGRES_USER, MYSQL_DATABASE, DB_PASS or
// DB_USER_PASSWORD. Each ending is one of databaseParts.
var databaseName = regexp.MustCompile(`^(?:\w+_)?(?:DB|DATABASE|POSTGRES|POSTGRESQL|PG|MYSQL|MARIADB|SQL|RDS)` +
	`_?(?:\w+_)??(HOST|HOSTNAME|SERVER|PORT|NAME|DBNAME|DATABASE|DB|USER|USERNAME|PASSWORD|PASS|PWD)$`)

// otherStore matches the variables of a store that is not the SQL one.
var otherStore = regexp.MustCompile(`REDIS|MONGO|ELASTIC|MEMCACHE|TEST`)

var databaseParts = map[string]string{"HOST": "HOST", "HOSTNAME": "HOST", "SERVER": "HOST", "PORT": "PORT",
	"NAME": "NAME", "DBNAME": "NAME", "DATABASE": "NAME", "DB": "NAME", "USER": "USER", "USERNAME": "USER",
	"PASSWORD": "PASS", "PASS": "PASS", "PWD": "PASS"}

func mailVars(vars map[string]string, language string) {
	port := strconv.Itoa(MailSMTPPort)
	for _, k := range []string{"MAIL_HOST", "SMTP_HOST", "EMAIL_HOST"} {
		if has(vars, k) {
			vars[k] = MailService
		}
	}
	for _, k := range []string{"MAIL_PORT", "SMTP_PORT", "EMAIL_PORT"} {
		if has(vars, k) {
			vars[k] = port
		}
	}
	if has(vars, "MAIL_MAILER") {
		vars["MAIL_MAILER"] = "smtp"
	}
	for _, k := range []string{"MAIL_SCHEME", "MAIL_ENCRYPTION", "MAIL_USERNAME", "MAIL_PASSWORD"} {
		if has(vars, k) {
			vars[k] = "null"
		}
	}
	if language == "java" {
		vars["SPRING_MAIL_HOST"] = MailService
		vars["SPRING_MAIL_PORT"] = port
	}
}

// HasMail reports whether the variables of .env.example configure outgoing mail.
func HasMail(example []Var) bool {
	return slices.ContainsFunc(example, func(v Var) bool {
		return slices.Contains([]string{"MAIL_HOST", "MAIL_MAILER", "SMTP_HOST", "EMAIL_HOST"}, v.Key)
	})
}

func has(vars map[string]string, k string) bool {
	_, ok := vars[k]
	return ok
}

// mongoNames are the variables the applications read the MongoDB connection from.
var mongoNames = []string{"MONGO_URI", "MONGODB_URI", "MONGO_URL", "MONGODB_URL"}

// mongoAddress matches the other names of that address, which a project chooses as it likes.
var mongoAddress = regexp.MustCompile(`(?i)mongo\w*(?:ur[il]|conn\w*|string|db|address)$|mongo(?:db|ose)?$|` +
	`^(?:db|database)(?:_?(?:ur[il]|conn\w*|string|address))?$`)

// mongoVars points the MongoDB connection to the sandbox when the recipe has its MongoDB, whatever the project or
// config.yml say, as for the SQL databases (CA-DAT-01.3). DATABASE_URL changes only when it is a MongoDB address or
// empty: an application may keep a SQL database there.
func mongoVars(vars map[string]string, rc recipe.Recipe) {
	i := slices.IndexFunc(rc.Services, func(s recipe.Service) bool { return s.Engine == EngineMongo })
	if i < 0 {
		return
	}
	uri := MongoURI(rc.Services[i].Name)
	for _, k := range mongoNames {
		vars[k] = uri
	}
	for k, v := range vars {
		if strings.HasPrefix(v, "mongodb") || v == "" && mongoAddress.MatchString(k) {
			vars[k] = uri
		}
	}
	if v, ok := vars["DATABASE_URL"]; !ok || v == "" || strings.HasPrefix(v, "mongodb") {
		vars["DATABASE_URL"] = uri
	}
}

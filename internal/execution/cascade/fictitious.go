package cascade

import (
	"cmp"
	"context"
	"regexp"
	"slices"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Fictitious values of the variables that the code requires and nothing else fills (E-95).
const (
	fictitiousText   = "bunji-placeholder"
	fictitiousHost   = "bunji-placeholder.invalid"
	fictitiousBind   = "0.0.0.0"
	fictitiousFolder = "/tmp"
	fictitiousURL    = "http://" + fictitiousHost
	// fictitiousOwn is the address at which the browser and the replica open the application (D-18): a login that
	// checks where a request comes from accepts it.
	fictitiousOwn    = "http://127.0.0.1"
	fictitiousMail   = "placeholder@example.test"
	fictitiousNumber = "60"
	fictitiousSwitch = "0"
	// fictitiousSecret is long enough for the keys of JWT and of the sessions; it is no secret.
	fictitiousSecret = "bunji-placeholder-secret-0123456789abcdef0123456789abcdef"
)

var (
	// databaseVar matches the variables of a store of data: their address is never invented, the sandbox writes the one
	// of its own database or the application says which one is missing.
	databaseVar = regexp.MustCompile(`(?i)(?:^|_)(?:DB|DATABASE|DSN|SQL\w*|MYSQL\w*|MARIA\w*|POSTGRES\w*|PG\w*|` +
		`MONGO\w*|REDIS\w*|ELASTIC\w*|CASSANDRA|NEO4J|COUCH\w*|DYNAMO\w*|FIRESTORE|SUPABASE\w*|PRISMA\w*)(?:_|$)`)
	// meaningVar matches the variables whose value the program looks up, as a module, a mode or a file: any
	// invented one changes the failure for another that is harder to read.
	meaningVar = regexp.MustCompile(`(?i)(?:^|_)(?:MODULE|SETTINGS|CONFIG|CONFIGURATION|ENV|ENVIRONMENT|MODE|HOME|` +
		`PATH|FILE|ROOT|CLASS|BACKEND|DRIVER|ENGINE)$`)
	folderVar = regexp.MustCompile(`(?i)(?:^|_)(?:DIR|DIRECTORY|FOLDER)$`)
	// bindVar matches the address at which a server listens.
	bindVar = regexp.MustCompile(`(?i)^(?:(?:SERVER|LISTEN|BIND)_)?(?:HOST|HOSTNAME)$|` +
		`(?:^|_)BIND(?:_ADDR(?:ESS)?)?$`)
	portVar   = regexp.MustCompile(`(?i)(?:^|_)PORT$`)
	urlVar    = regexp.MustCompile(`(?i)(?:^|_)(?:URL|URI|ENDPOINT|ORIGIN|BASE_URL)$`)
	hostVar   = regexp.MustCompile(`(?i)(?:^|_)(?:HOST|HOSTNAME|DOMAIN)$`)
	mailVar   = regexp.MustCompile(`(?i)(?:^|_)(?:E?MAIL|MAIL_FROM|FROM_ADDRESS|SENDER)(?:_|$)`)
	numberVar = regexp.MustCompile(`(?i)_(?:TIMEOUT|TTL|LIMIT|SIZE|MAX|MIN|COUNT|DAYS|HOURS|MINUTES|SECONDS|MS|` +
		`EXPIRES?(?:_IN)?|EXPIRATION|AGE|RETRIES|WORKERS|INTERVAL)$`)
	secretVar = regexp.MustCompile(`(?i)SECRET|PASSWORD|TOKEN|SALT|PRIVATE_KEY|_KEY$`)
	switchVar = regexp.MustCompile(`(?i)^(?:DEBUG|ENABLE_\w+|USE_\w+|IS_\w+)$|_(?:DEBUG|ENABLED?|ON)$`)
)

// frameworkValues are the settings of Django that authors also read from a variable and whose value is the name of a
// class: the documented default of Django is the only one that is always there.
var frameworkValues = map[string]string{"EMAIL_BACKEND": "django.core.mail.backends.smtp.EmailBackend"}

// fictitiousValue returns the value that a variable gets when the code cannot start without it, or "" when it gets
// none: a store of data, a port or a value with a meaning for the program.
func fictitiousValue(name string) string {
	switch {
	case databaseVar.MatchString(name) || portVar.MatchString(name) || meaningVar.MatchString(name):
		return ""
	case bindVar.MatchString(name):
		return fictitiousBind
	case folderVar.MatchString(name):
		return fictitiousFolder
	case secretVar.MatchString(name):
		return fictitiousSecret
	case urlVar.MatchString(name) && ownName.MatchString(name):
		return fictitiousOwn
	case urlVar.MatchString(name):
		return fictitiousURL
	case hostVar.MatchString(name):
		return fictitiousHost
	case mailVar.MatchString(name):
		return fictitiousMail
	case numberVar.MatchString(name):
		return fictitiousNumber
	case switchVar.MatchString(name):
		return fictitiousSwitch
	}
	return fictitiousText
}

// fillRequired gives at once a fictitious value to the variables that the code of each component reads without a
// default and that nothing else fills, instead of finding them one failed start after another (E-95). The secrets,
// the connections and the simulators keep the values of the sandbox, and the variables that name a service are asked.
func (c Cascade) fillRequired(ctx context.Context, rc *recipe.Recipe, rep Report, t sandbox.Target) {
	asked := map[string]bool{}
	for _, h := range rep.ServiceHints {
		asked[h.Variable] = true
	}
	for i := range rc.Components {
		x := &rc.Components[i]
		var filled []string
		for _, name := range requiredWithoutValue(*x, *rc, t) {
			if value := cmp.Or(frameworkValues[name], fictitiousValue(name)); value != "" && !asked[name] {
				setVar(&x.Env, name, value)
				filled = append(filled, name)
			}
		}
		if len(filled) > 0 {
			c.logger().InfoContext(ctx, "fictitious values for the variables that the code requires",
				"component", x.Name, "variables", filled)
		}
	}
}

// requiredWithoutValue returns the variables that the code of comp reads without a default and that the environment of
// the sandbox leaves without a value. The ones of .env.example are not: the application gets them empty.
func requiredWithoutValue(comp recipe.Component, rc recipe.Recipe, t sandbox.Target) []string {
	example, err := sandbox.ReadExample(t.SrcDir, comp.Path)
	if err != nil {
		return nil
	}
	required, err := sandbox.RequiredVars(t.SrcDir, comp.Path)
	if err != nil {
		return nil
	}
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Example: example, Required: required, Language: comp.Language,
		Port: comp.Port, Recipe: rc, Config: t.Config, Component: comp.Env}, zeros{})
	if err != nil {
		return nil
	}
	var names []string
	for _, name := range env.Missing {
		isRequired := slices.ContainsFunc(required, func(v sandbox.Var) bool { return v.Key == name })
		inExample := slices.ContainsFunc(example, func(v sandbox.Var) bool { return v.Key == name })
		if isRequired && !inExample {
			names = append(names, name)
		}
	}
	return names
}

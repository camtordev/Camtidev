package sandbox

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Redis of the sandbox, for the sessions, the cache and the queues of the applications that declare it (D-23). The
// service has the name that most projects give to theirs in Docker, so an address in their code may already be right.
const (
	RedisService = "redis"
	RedisPort    = 6379
	EngineRedis  = "redis"
	redisURL     = "redis://redis:6379"

	// redisEnv gives the hooks the name of the service.
	redisEnv = "BUNJI_REDIS_HOST"
	// redisNodeName is the hook of Node in the work directory. The one of Python is in the same file as the SQL one,
	// since Python loads only one.
	redisNodeName   = "redis-redirect.cjs"
	redisNodePath   = "/etc/bunji/" + redisNodeName
	redisNodeOption = "--require " + redisNodePath
)

// redisNodeHook sends to the service what a Node application opens at the local address of Redis, which is the default
// of its clients and what many projects write in their code.
//
//go:embed redis-redirect.cjs
var redisNodeHook []byte

// Redis returns the Redis service: empty at start, without a password and without anything kept on disk.
func Redis() recipe.Service {
	return recipe.Service{Name: RedisService, Kind: recipe.KindOther, Engine: EngineRedis, Image: imageRedis,
		Port: RedisPort, Command: []string{"redis-server", "--save", "", "--appendonly", "no"},
		Healthcheck: []string{"CMD", "redis-cli", "ping"}}
}

// HasRedis reports whether a recipe has the Redis of the sandbox.
func HasRedis(rc recipe.Recipe) bool {
	return slices.ContainsFunc(rc.Services, func(s recipe.Service) bool { return s.Engine == EngineRedis })
}

var (
	// redisPart matches the variables with a part of the address of Redis: REDIS_HOST, SPRING_REDIS_PORT, REDIS_URL.
	redisPart = regexp.MustCompile(`REDIS(?:_\w+?)??_?(URL|URI|DSN|HOST|HOSTNAME|SERVER|ENDPOINT|PORT|USER|USERNAME|` +
		`PASSWORD|PASS|TLS|SSL)$`)
	// redisAddress matches the server of an address of Redis, without its database.
	redisAddress = regexp.MustCompile(`^rediss?://[^/]*`)
	// brokerURL matches the address of the queues that Redis can keep.
	brokerURL = regexp.MustCompile(`^(CELERY_\w+|BROKER)_(URL|BACKEND)$`)
)

// redisVars points an application to the Redis of the sandbox, whatever the project or config.yml say, as for the
// databases. The names that the frameworks read are always given: with a default in the code, nothing says that the
// application reads them.
func redisVars(vars map[string]string, rc recipe.Recipe, language string) {
	if !HasRedis(rc) {
		return
	}
	port := strconv.Itoa(RedisPort)
	for k, v := range vars {
		if m := redisPart.FindStringSubmatch(k); m != nil {
			switch m[1] {
			case "URL", "URI", "DSN":
				if !redisAddress.MatchString(v) {
					vars[k] = redisURL
				}
			case "HOST", "HOSTNAME", "SERVER", "ENDPOINT":
				vars[k] = RedisService
			case "PORT":
				vars[k] = port
			case "TLS", "SSL":
				vars[k] = "false"
			}
		} else if v == "" && brokerURL.MatchString(k) {
			vars[k] = redisURL
		}
		if redisAddress.MatchString(vars[k]) {
			vars[k] = redisAddress.ReplaceAllString(vars[k], redisURL)
		}
	}
	always := []string{"REDIS_URL", redisURL, "REDIS_HOST", RedisService, "REDIS_PORT", port}
	if language == "java" {
		always = append(always, "SPRING_DATA_REDIS_HOST", RedisService, "SPRING_DATA_REDIS_PORT", port,
			"SPRING_REDIS_HOST", RedisService, "SPRING_REDIS_PORT", port)
	}
	for i := 0; i < len(always); i += 2 {
		if vars[always[i]] == "" {
			vars[always[i]] = always[i+1]
		}
	}
}

// withoutRedisPassword leaves the user and the password of Redis empty, which is right here and not a value that is
// missing: the service has none, and refuses a client that sends one. Laravel reads the text null as nothing.
func (e *Env) withoutRedisPassword(rc recipe.Recipe, language string, names []string) {
	if !HasRedis(rc) {
		return
	}
	for _, k := range names {
		m := redisPart.FindStringSubmatch(k)
		if m == nil || !slices.Contains([]string{"USER", "USERNAME", "PASSWORD", "PASS"}, m[1]) {
			continue
		}
		e.Vars[k] = ""
		if language == "php" {
			e.Vars[k] = "null"
		}
		is := func(name string) bool { return name == k }
		e.Missing, e.Generated = slices.DeleteFunc(e.Missing, is), slices.DeleteFunc(e.Generated, is)
	}
}

// redirectRedis loads the hooks in the components of Python and Node of a recipe with Redis, after the SQL ones.
func redirectRedis(rc recipe.Recipe, workDir string, env map[string]map[string]string) error {
	if !HasRedis(rc) {
		return nil
	}
	hooks := map[string][]byte{}
	for _, c := range rc.Components {
		vars := env[c.Name]
		switch c.Language {
		case "javascript", "typescript":
			vars[nodeOptions] = strings.TrimSpace(vars[nodeOptions] + " " + redisNodeOption)
			hooks[redisNodeName] = redisNodeHook
		case "python":
			if !strings.Contains(vars[pythonPath], sqlPythonDir) {
				vars[pythonPath] = strings.TrimSuffix(sqlPythonDir+":"+vars[pythonPath], ":")
			}
			hooks[sqlPythonName] = sqlPythonHook
		default:
			continue
		}
		vars[redisEnv] = RedisService
	}
	for name, hook := range hooks {
		// The processes of the containers run as other users.
		if err := os.WriteFile(filepath.Join(workDir, name), hook, 0o644); err != nil {
			return fmt.Errorf("sandbox: write %s: %w", name, err)
		}
	}
	return nil
}

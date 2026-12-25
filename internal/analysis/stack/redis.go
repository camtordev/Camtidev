package stack

import (
	"path"
	"regexp"
	"slices"
)

var (
	// redisClient matches, by manifest, the clients of Redis and the libraries of sessions, cache and queues that
	// cannot work without it. The ones that can use another store, as celery alone, do not count.
	redisClient = map[string]*regexp.Regexp{
		"package.json": regexp.MustCompile(`"(redis|ioredis|connect-redis|bull|bullmq|bee-queue|kue|rate-limit-redis|` +
			`@redis/client|cache-manager-redis\w*|socket\.io-redis|@socket\.io/redis-adapter)"\s*:`),
		"Gemfile":          regexp.MustCompile(`(?m)^\s*gem\s*\(?\s*["'](redis[\w-]*|sidekiq|resque|hiredis)["']`),
		"composer.json":    regexp.MustCompile(`"(predis/predis|ext-redis|laravel/horizon)"\s*:`),
		"pom.xml":          javaRedis,
		"build.gradle":     javaRedis,
		"build.gradle.kts": javaRedis,
		"go.mod":           regexp.MustCompile(`(?m)/(go-redis|redigo)\b`),
		"requirements.txt": regexp.MustCompile(`(?mi)^\s*` + pythonRedis),
		"pyproject.toml":   regexp.MustCompile(`(?mi)(?:^|["'])\s*` + pythonRedis),
		"Pipfile":          regexp.MustCompile(`(?mi)^\s*["']?` + pythonRedis),
	}
	javaRedis = regexp.MustCompile(`data-redis|session-data-redis|<artifactId>(jedis|lettuce-core|redisson)|` +
		`["':](jedis|lettuce-core|redisson)\b`)
	// redisStore matches what an example environment keeps in Redis. Only its address says nothing: the one of
	// Laravel has it in every project.
	redisStore = regexp.MustCompile(`(?m)^(?:REDIS_URL=\S|(?:CACHE_DRIVER|CACHE_STORE|SESSION_DRIVER|QUEUE_DRIVER|` +
		`QUEUE_CONNECTION|BROADCAST_DRIVER|BROADCAST_CONNECTION)=["']?redis\b|[A-Z_]+=["']?rediss?://)`)
	redisImage = regexp.MustCompile(`(?m)^\s*image:\s*["']?(?:[\w.-]+/)*(?:redis|valkey)(?:-stack\w*)?(?::|["']?\s*$)`)
)

const pythonRedis = `(redis|aioredis|django-redis\w*|channels[-_]redis|rq|django-rq|flask-rq2?|fakeredis|` +
	`celery\[[^\]]*redis[^\]]*\])` +
	`(?:\[[^\]]*\])?\s*(?:[=<>~!;"',@]|$)`

// redisDeclared reports whether the project uses Redis: a manifest has a client, its example environment keeps
// something there or its compose file starts one.
func redisDeclared(s *scan) bool {
	return envExampleHas(s, redisStore) || slices.ContainsFunc(s.files, func(rel string) bool {
		base := path.Base(rel)
		if slices.Contains(composeFiles, base) {
			return redisImage.MatchString(s.code(rel))
		}
		re := redisClient[base]
		return re != nil && re.MatchString(s.code(rel))
	})
}

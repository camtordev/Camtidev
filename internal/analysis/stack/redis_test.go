package stack_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/stack"
)

// HU-ANA-01, D-23: a project uses Redis when a manifest declares a client, when its example environment keeps something
// there or when its compose file starts one; the address that every Laravel project has is not enough.
func TestANA01_ProjectsThatDeclareRedis(t *testing.T) {
	d, err := stack.NewEmbedded()
	require.NoError(t, err)
	for _, c := range []struct {
		file, content string
		want          bool
	}{
		{"package.json", `{"dependencies": {"connect-redis": "^7.0.0"}}`, true},
		{"package.json", `{"dependencies": {"express": "4"}, "keywords": ["redis"]}`, false},
		{"requirements.txt", "Flask==2\nredis==5.0.1\n", true},
		{"requirements.txt", "celery[redis]>=5\n", true},
		{"requirements.txt", "celery==5\nredistribute==1\n", false},
		{"pyproject.toml", "dependencies = [\n  \"django\",\n  \"redis\",\n]\n", true},
		{"Gemfile", "gem \"sidekiq\"\n", true},
		{"Gemfile", "# gem \"redis\", \"~> 4.0\"\n", false},
		{"composer.json", `{"require": {"predis/predis": "^2.0"}}`, true},
		{"pom.xml", "<artifactId>spring-boot-starter-data-redis</artifactId>", true},
		{"go.mod", "require github.com/redis/go-redis/v9 v9.0.0\n", true},
		{".env.example", "CACHE_DRIVER=file\nREDIS_HOST=127.0.0.1\nREDIS_PORT=6379\n", false},
		{".env.example", "SESSION_DRIVER=redis\n", true},
		{".env.example", "CELERY_BROKER_URL=redis://localhost:6379/0\n", true},
		{"docker-compose.yml", "services:\n  cache:\n    image: redis:7.4-alpine\n", true},
		{"docker-compose.yml", "services:\n  web:\n    image: me/redis-admin:1\n", false},
	} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, c.file), []byte(c.content), 0o600))
		rep, err := d.DetectStack(context.Background(), dir)
		require.NoError(t, err)
		assert.Equal(t, c.want, rep.Redis, "%s: %s", c.file, c.content)
	}
}

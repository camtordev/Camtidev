package sandbox

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// HU-EJE-06, D-23: an application that declares Redis gets the address of the one of the sandbox under every name,
// keeps the number of its database, and never sends a password. Without the service nothing changes.
func TestEJE06_RedisOfTheSandbox(t *testing.T) {
	example := []Var{{Key: "REDIS_HOST", Value: "cache.example.com"}, {Key: "REDIS_PASSWORD", Value: ""},
		{Key: "CELERY_BROKER_URL", Value: "rediss://u:p@cloud.example.com:6380/2"}, {Key: "REDIS_TLS", Value: "true"},
		{Key: "SITE", Value: "x"}}
	rc := recipe.Recipe{Services: []recipe.Service{Redis()}}
	env, err := GenerateEnv(EnvInput{Recipe: rc, Example: example, Language: "python",
		Config: map[string]string{"REDIS_URL": "redis://elsewhere:1/3"}}, bytes.NewReader(make([]byte, 256)))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"REDIS_HOST": "redis", "REDIS_PORT": "6379", "REDIS_PASSWORD": "",
		"REDIS_URL": "redis://redis:6379/3", "CELERY_BROKER_URL": "redis://redis:6379/2", "REDIS_TLS": "false",
		"SITE": "x"}, env.Vars)
	assert.Empty(t, env.Missing)
	assert.Empty(t, env.Generated)

	env, err = GenerateEnv(EnvInput{Recipe: rc, Example: example, Language: "php"}, bytes.NewReader(make([]byte, 256)))
	require.NoError(t, err)
	assert.Equal(t, "null", env.Vars["REDIS_PASSWORD"])
	env, err = GenerateEnv(EnvInput{Recipe: rc, Language: "java"}, bytes.NewReader(make([]byte, 256)))
	require.NoError(t, err)
	assert.Equal(t, "redis", env.Vars["SPRING_DATA_REDIS_HOST"])

	env, err = GenerateEnv(EnvInput{Example: example}, bytes.NewReader(make([]byte, 256)))
	require.NoError(t, err)
	assert.Equal(t, "cache.example.com", env.Vars["REDIS_HOST"])
	assert.NotContains(t, env.Vars, "REDIS_URL")
}

// HU-EJE-06, D-23: the hooks are loaded in the components of Node and Python, once beside the ones of SQL, and a
// container that mounts none gets its environment back.
func TestEJE06_RedisHooksInTheComponents(t *testing.T) {
	for _, withSQL := range []bool{false, true} {
		rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "python", Port: 5000},
			{Name: "api", Language: "javascript", Port: 3000}, {Name: "old", Language: "php", Port: 80}}}
		mounts := 1
		if withSQL {
			db, _ := DatabaseService("mysql")
			rc.Services, mounts = append(rc.Services, db), 2
		}
		rc.Services = append(rc.Services, Redis())
		env := map[string]map[string]string{"app": {"PYTHONPATH": "/app/src"}, "api": {}, "old": {}}
		dir := t.TempDir()

		require.NoError(t, redirectSQL(rc, dir, env))
		require.NoError(t, redirectRedis(rc, dir, env))

		assert.Equal(t, "/etc/bunji/python:/app/src", env["app"]["PYTHONPATH"])
		assert.Equal(t, []string{"./sql_redirect.py:/etc/bunji/python/sitecustomize.py:ro"}, hookVolumes(env["app"]))
		assert.Len(t, hookVolumes(env["api"]), mounts)
		assert.Contains(t, hookVolumes(env["api"]), "./redis-redirect.cjs:/etc/bunji/redis-redirect.cjs:ro")
		assert.FileExists(t, filepath.Join(dir, redisNodeName))
		assert.Empty(t, env["old"])
		assert.Equal(t, map[string]string{"PYTHONPATH": "/app/src"}, WithoutHooks(env["app"]))
		assert.Empty(t, WithoutHooks(env["api"]))
	}
}

// HU-EJE-06, D-23: what a program opens at the local address of Redis gets to the one of the sandbox, in each way to
// open it, and any other address or port stays.
func TestEJE06_LocalRedisGoesToTheSandbox(t *testing.T) {
	const sandboxHost = "127.0.0.77" // stands for the service, at another address of this machine
	greetAt(t, net.JoinHostPort(sandboxHost, "6379"))
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, redisNodeName), redisNodeHook, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sitecustomize.py"), sqlPythonHook, 0o600))

	for _, c := range []struct {
		program string
		args    []string
	}{
		{"node", []string{"--require", filepath.Join(dir, redisNodeName), "-e", `
const net = require('net');
const read = (open) => new Promise((ok) => { let out = '';
  const s = open(); s.on('data', (d) => { out += d; }); s.on('end', () => ok(out)); s.on('error', () => ok('none')); });
(async () => {
  console.log([await read(() => net.connect({ port: 6379, host: '127.0.0.1' })), await read(() => net.connect(6379)),
    await read(() => net.createConnection(6379, 'localhost')),
    await read(() => new net.Socket().connect({ port: '6379' })),
    await read(() => net.connect({ port: 6379, host: '127.0.0.78' })), await read(() => net.connect(6378))].join());
})();`}},
		{"python3", []string{"-c", `
import asyncio, socket
def read(host, port=6379):
    try:
        with socket.create_connection((host, port), timeout=5) as s:
            return s.recv(20).decode()
    except OSError:
        return "none"
async def other():
    r, w = await asyncio.open_connection("127.0.0.1", 6379)
    out = (await r.read(20)).decode(); w.close()
    return out
print(",".join([read("127.0.0.1"), read("localhost"), asyncio.run(other()), read("127.0.0.77"), read("127.0.0.78"),
    read("127.0.0.1", 6378)]))`}},
	} {
		bin, err := exec.LookPath(c.program)
		if err != nil {
			t.Logf("no %s here", c.program)
			continue
		}
		cmd := exec.CommandContext(t.Context(), bin, c.args...)
		cmd.Env = append(os.Environ(), "BUNJI_REDIS_HOST="+sandboxHost, "PYTHONPATH="+dir)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		assert.Equal(t, "sandbox,sandbox,sandbox,sandbox,none,none\n", string(out), c.program)
	}
}

// greetAt answers "sandbox" to every connection at an address, or skips the test when it is not free.
func greetAt(t *testing.T, address string) {
	t.Helper()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", address)
	if err != nil {
		t.Skipf("no address for the test: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("sandbox"))
			_ = c.Close()
		}
	}()
}

package replica_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// mongoDocker is a fakeDocker with the MongoDB container of a deployment, where every command prints port.
type mongoDocker struct {
	fakeDocker
	port     string
	filters  string
	commands [][]string
	targets  []string
}

func (d *mongoDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch path := r.URL.Path; {
	case strings.HasSuffix(path, "/containers/json"):
		d.filters = r.URL.Query().Get("filters")
		_, _ = w.Write([]byte(`[{"Id":"m","Names":["/bunji-demo-db-1"],"State":"running"}]`))
	case strings.HasSuffix(path, "/exec"):
		var req struct{ Cmd []string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		d.commands = append(d.commands, req.Cmd)
		d.targets = append(d.targets, path)
		_, _ = w.Write([]byte(`{"Id":"e1"}`))
	case strings.HasSuffix(path, "/exec/e1/start"):
		header := make([]byte, 8)
		header[0] = 1
		binary.BigEndian.PutUint32(header[4:], uint32(len(d.port)))
		_, _ = w.Write(append(header, d.port...))
	case strings.HasSuffix(path, "/exec/e1/json"):
		_, _ = io.WriteString(w, `{"ExitCode":0}`)
	default:
		d.fakeDocker.ServeHTTP(w, r)
	}
}

// CA-REP-02.1 and CA-REP-06.3 for MongoDB: the session gets its own server in the MongoDB container of its deployment,
// every variable with an address of MongoDB, the one of the hook too, points to it and keeps its database, and closing
// the session removes it. The rest of the environment does not change and the container still mounts nothing.
func TestREP02_1_EachSessionHasItsOwnMongoDB(t *testing.T) {
	docker := &mongoDocker{port: "27105\n"}
	srv := httptest.NewServer(docker)
	t.Cleanup(srv.Close)
	app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(app.Close)
	u, err := url.Parse(app.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(u.Port())
	require.NoError(t, err)
	d, err := replica.NewDocker("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	require.NoError(t, err)
	const load = "--require /etc/bunji/mongo-redirect.cjs"
	b := &replica.DockerBackend{Docker: d, Network: "bunji-demo_sandbox", Spec: replica.SessionSpec{
		Image: "sha256:web", Port: port,
		Mongo: &replica.SessionMongo{Service: "db", Port: 27017, Template: "/t.archive"},
		Env: map[string]string{
			"BUNJI_MONGO_URI": "mongodb://db:27017/app", "MONGO_URI": "mongodb://db/app?retryWrites=true",
			"MONGO_AUTH": "mongodb://u:p@db:27017", "ATLAS": "mongodb+srv://u:p@c0.example.net/shop?w=majority",
			"MONGO_HOST": "db", "MONGO_PORT": "27017", "MONGO_ADDR": "db:27017",
			"PORT": "27017", "SITE": "http://db:27017/app", "NODE_OPTIONS": load}},
		Address: func(context.Context, string) (string, error) { return u.Hostname(), nil }}
	key := replica.SessionPrefix + "00aag1"

	_, err = b.Prepare(context.Background(), key)
	require.NoError(t, err)

	assert.ElementsMatch(t, []string{
		"BUNJI_MONGO_URI=mongodb://db:27105/app", "MONGO_URI=mongodb://db:27105/app?retryWrites=true",
		"MONGO_AUTH=mongodb://u:p@db:27105", "ATLAS=mongodb://db:27105/shop",
		"MONGO_HOST=db", "MONGO_PORT=27105", "MONGO_ADDR=db:27105",
		"PORT=27017", "SITE=http://db:27017/app", "NODE_OPTIONS=" + load}, docker.created.Env)
	assert.Empty(t, docker.created.HostConfig.Binds)
	assert.Empty(t, docker.created.HostConfig.Mounts)
	assert.Contains(t, docker.filters, "com.docker.compose.project=bunji-demo\"")
	assert.Contains(t, docker.filters, "com.docker.compose.service=db\"")
	require.Len(t, docker.commands, 1)
	assert.Equal(t, []string{"s_00aag1", "/t.archive"}, docker.commands[0][4:])

	require.NoError(t, b.Destroy(context.Background(), key))
	require.Len(t, docker.commands, 2)
	assert.Equal(t, []string{"s_00aag1"}, docker.commands[1][4:])
	assert.Contains(t, docker.calls, "DELETE containers/"+key)
	for _, target := range docker.targets {
		assert.Contains(t, target, "/containers/bunji-demo-db-1/exec")
	}
}

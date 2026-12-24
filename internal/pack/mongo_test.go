package pack_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// mongoCompose is the run of a Node application whose only database is MongoDB.
const mongoCompose = `services:
  db:
    image: mongo:5.0
    healthcheck:
      test: [CMD, mongosh, --quiet, --eval, db.adminCommand('ping')]
      interval: 2s
  app:
    image: shop-app:latest
    environment:
      NODE_OPTIONS: --require /etc/bunji/mongo-redirect.cjs
      BUNJI_MONGO_URI: mongodb://db:27017/app
      MONGO_URI: mongodb://db:27017/app
    volumes:
      - ./mongo-redirect.cjs:/etc/bunji/mongo-redirect.cjs:ro
    ports:
      - 127.0.0.1::3000
`

func mongoRun(t *testing.T) pack.Source {
	t.Helper()
	src := hookRun(t, mongoCompose)
	src.Database, src.Mongo = nil, "db"
	return src
}

// CA-EMP-01.1 and CA-EMP-02.1: the package has the data of MongoDB, readable by the user of its image, and the
// service of the deployment loads it on its first start and is not healthy before that. Nothing says that the system
// has no database.
func TestEMP01_1_ThePackageHasTheDataOfMongoDB(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")
	m, err := pack.Package(context.Background(), mongoRun(t), out, &hookDocker{fakeDocker: fakeDocker{
		dump: []byte("archive")}})
	require.NoError(t, err)

	for name, want := range map[string]string{pack.MongoDumpFile: "archive", pack.MongoLoadFile: "mongorestore"} {
		path := filepath.Join(out, pack.DataDir, name)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(data), want)
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	}
	assert.NoFileExists(t, filepath.Join(out, pack.DataDir, pack.NoDataFile))
	db := renderedServices(t, out)["db"]
	assert.Equal(t, []any{
		"./data/bunji-mongo.archive:/docker-entrypoint-initdb.d/bunji-mongo.archive:ro",
		"./data/bunji-mongo.sh:/docker-entrypoint-initdb.d/bunji-mongo.sh:ro"}, db["volumes"])
	assert.Contains(t, fmt.Sprint(db["healthcheck"]), "--host \"$$(hostname)\"")
	assert.Empty(t, m.Components[4].Note)
	_, err = manifest.Verify(out)
	require.NoError(t, err)
}

// CA-REP-02.1 and CA-REP-11.1: with sessions, session.json says how to clone MongoDB, the image has the hook, the
// package does not warn, and the replica may only run commands in the MongoDB container: both the guard and the socket
// proxy get its exact prefix.
func TestREP02_1_TheSessionsCloneMongoDB(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")
	d := &hookDocker{}
	m, err := pack.Package(context.Background(), withDemoSessions(mongoRun(t)), out, d)
	require.NoError(t, err)

	assert.Equal(t, map[string]string{"/etc/bunji/mongo-redirect.cjs": "// mongo"}, d.files)
	spec := readSpec(t, out)
	assert.Nil(t, spec.Database)
	assert.Equal(t, &replica.SessionMongo{Service: "db", Port: 27017,
		Template: "/docker-entrypoint-initdb.d/bunji-mongo.archive"}, spec.Mongo)
	assert.Equal(t, "mongodb://db:27017/app", spec.Env["BUNJI_MONGO_URI"])
	assert.Equal(t, "--require /etc/bunji/mongo-redirect.cjs", spec.Env["NODE_OPTIONS"])
	assert.False(t, pack.SharesMongo(m))
	services := renderedServices(t, out)
	assert.Contains(t, services[pack.ReplicaService]["depends_on"], "db")
	guard := services[pack.GuardService]["command"].([]any)
	assert.Contains(t, strings.Join(words(guard), " "), "--project ${BUNJI_PROJECT:?}-db --config")
	proxy := strings.Join(words(services[pack.SocketProxyService]["command"].([]any)), " ")
	assert.Contains(t, proxy, `containers/${BUNJI_PROJECT:?}-db-[a-zA-Z0-9_.-]*/exec`)
}

// HU-REP-02: beside a SQL database, the sessions still share MongoDB, now with the data of the run, and the package
// warns about it. The guard keeps to the SQL database.
func TestREP02_MongoDBBesideASQLDatabaseIsShared(t *testing.T) {
	src := withDemoSessions(hookRun(t, hookCompose))
	src.Mongo = "mongo"
	out := filepath.Join(t.TempDir(), "pkg")
	m, err := pack.Package(context.Background(), src, out, &hookDocker{fakeDocker: fakeDocker{dump: []byte("d")}})
	require.NoError(t, err)

	assert.True(t, pack.SharesMongo(m))
	assert.Nil(t, readSpec(t, out).Mongo)
	assert.FileExists(t, filepath.Join(out, pack.DataDir, pack.MongoDumpFile))
	assert.FileExists(t, filepath.Join(out, pack.DataDir, pack.DumpFile))
	guard := renderedServices(t, out)[pack.GuardService]["command"].([]any)
	assert.Contains(t, strings.Join(words(guard), " "), "--project ${BUNJI_PROJECT:?} --config")
}

// CA-EMP-01.1: a MongoDB that the compose file of the run does not have is an error, not a package without its data.
func TestEMP01_1_UnknownMongoDBService(t *testing.T) {
	src := mongoRun(t)
	src.Mongo = "other"
	_, err := pack.Package(context.Background(), src, filepath.Join(t.TempDir(), "pkg"), &hookDocker{})
	require.ErrorIs(t, err, pack.ErrCompose)
}

func words(list []any) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

package pack_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// hookCompose is the run of a Node application with a SQL database and MongoDB, whose addresses are in its code: the
// sandbox mounts the hooks that send its connections to its own services.
const hookCompose = `services:
  db:
    image: mysql:8.4
  mongo:
    image: mongo:5.0
  app:
    image: shop-app:latest
    environment:
      NODE_OPTIONS: --no-warnings --require /etc/bunji/mongo-redirect.cjs --require /etc/bunji/sql-redirect.cjs
      BUNJI_MONGO_URI: mongodb://mongo:27017/app
      BUNJI_SQL_URL: mysql://sandbox:sandbox@db:3306/app
    volumes:
      - ./mongo-redirect.cjs:/etc/bunji/mongo-redirect.cjs:ro
      - ./sql-redirect.cjs:/etc/bunji/sql-redirect.cjs:ro
    ports:
      - 127.0.0.1::3000
`

// hookDocker is a fakeDocker that adds files to images.
type hookDocker struct {
	fakeDocker
	ref   string
	files map[string]string
}

const derivedImage = "sha256:derived"

func (d *hookDocker) AddFiles(_ context.Context, ref string, files []pack.ImageFile) (string, error) {
	d.ref, d.files = ref, map[string]string{}
	for _, f := range files {
		data, err := os.ReadFile(f.Source)
		if err != nil {
			return "", err
		}
		d.files[f.Path] = string(data)
	}
	return derivedImage, nil
}

func hookRun(t *testing.T, compose string) pack.Source {
	t.Helper()
	src := writeRun(t)
	for name, content := range map[string]string{"compose.yml": compose, "sql-redirect.cjs": "// sql",
		"mongo-redirect.cjs": "// mongo"} {
		require.NoError(t, os.WriteFile(filepath.Join(src.ProjectDir, name), []byte(content), 0o600))
	}
	src.Database = &pack.Database{Service: "db", Engine: "mysql"}
	return src
}

func withDemoSessions(src pack.Source) pack.Source {
	src.Sessions = &pack.Sessions{SocketProxyImage: "proxy:1", DBName: "app", DBUser: "sandbox", DBPassword: "sandbox",
		DBPort: 3306}
	return src
}

func readSpec(t *testing.T, dir string) replica.SessionSpec {
	t.Helper()
	spec, err := replica.ReadSessionSpec(filepath.Join(dir, pack.SessionFile))
	require.NoError(t, err)
	return spec
}

// HU-REP-02, CA-REP-02.1: the application with the address of its database in the code reaches the one of its session.
// The image of the sessions has the hook, so the container needs no mount, and the compose file, the manifest and
// images.tar name that same image.
func TestREP02_1_TheImageOfTheSessionsHasTheSQLHook(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")
	d := &hookDocker{fakeDocker: fakeDocker{dump: []byte("--\n")}}

	m, err := pack.Package(context.Background(), withDemoSessions(hookRun(t, hookCompose)), out, d)
	require.NoError(t, err)

	assert.Equal(t, "shop-app:latest", d.ref)
	assert.Equal(t, map[string]string{"/etc/bunji/sql-redirect.cjs": "// sql"}, d.files)
	spec := readSpec(t, out)
	assert.Equal(t, derivedImage, spec.Image)
	assert.Equal(t, "mysql://sandbox:sandbox@db:3306/app", spec.Env["BUNJI_SQL_URL"])
	assert.Equal(t, []string{"--no-warnings", "--require", "/etc/bunji/sql-redirect.cjs"},
		strings.Fields(spec.Env["NODE_OPTIONS"]))
	assert.NotContains(t, spec.Env, "BUNJI_MONGO_URI")
	assert.Contains(t, m.Components[0].Images, manifest.Image{Service: "app", Ref: derivedImage})
	assert.Contains(t, d.saved[pack.ImagesFile], derivedImage)
	assert.Equal(t, derivedImage, renderedServices(t, out)["app"]["image"])
	_, err = manifest.Verify(out)
	require.NoError(t, err)
}

// HU-REP-02: the sessions do not clone MongoDB, so the package says it in its manifest; without MongoDB it does not.
func TestREP02_ThePackageWarnsAboutMongoDB(t *testing.T) {
	note := func(compose string) string {
		m, err := pack.Package(context.Background(), withDemoSessions(hookRun(t, compose)),
			filepath.Join(t.TempDir(), "pkg"), &hookDocker{})
		require.NoError(t, err)
		return m.Components[4].Note
	}
	assert.Contains(t, note(hookCompose), "MongoDB")
	assert.Empty(t, note(strings.ReplaceAll(hookCompose, "BUNJI_MONGO_URI: mongodb://mongo:27017/app", "A: b")))
}

// HU-REP-02: a package whose sessions would start without the hook their application needs is an error, not a
// deployment that fails later.
func TestREP02_NoSessionsWithoutTheirHook(t *testing.T) {
	_, err := pack.Package(context.Background(), withDemoSessions(hookRun(t, hookCompose)),
		filepath.Join(t.TempDir(), "pkg"), &fakeDocker{})
	require.ErrorContains(t, err, "hooks")

	unmounted := strings.ReplaceAll(hookCompose, "      - ./sql-redirect.cjs:/etc/bunji/sql-redirect.cjs:ro\n", "")
	_, err = pack.Package(context.Background(), withDemoSessions(hookRun(t, unmounted)),
		filepath.Join(t.TempDir(), "pkg"), &hookDocker{})
	require.ErrorIs(t, err, pack.ErrCompose)
}

// HU-EMP-02, CA-EMP-02.1: a deployment without sessions starts the system as the sandbox did: the hooks travel in
// files/, stay mounted at the same path and load with the same variables. No image changes.
func TestEMP02_1_ADeploymentWithoutSessionsKeepsTheHooks(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")
	d := &hookDocker{}

	_, err := pack.Package(context.Background(), hookRun(t, hookCompose), out, d)
	require.NoError(t, err)

	assert.Empty(t, d.ref)
	app := renderedServices(t, out)["app"]
	assert.Equal(t, []any{"./files/mongo-redirect.cjs:/etc/bunji/mongo-redirect.cjs:ro",
		"./files/sql-redirect.cjs:/etc/bunji/sql-redirect.cjs:ro"}, app["volumes"])
	env, err := json.Marshal(app["environment"])
	require.NoError(t, err)
	assert.JSONEq(t, `{"NODE_OPTIONS": "--no-warnings --require /etc/bunji/mongo-redirect.cjs `+
		`--require /etc/bunji/sql-redirect.cjs", "BUNJI_MONGO_URI": "mongodb://mongo:27017/app",
		"BUNJI_SQL_URL": "mysql://sandbox:sandbox@db:3306/app"}`, string(env))
	for name, want := range map[string]string{"sql-redirect.cjs": "// sql", "mongo-redirect.cjs": "// mongo"} {
		data, err := os.ReadFile(filepath.Join(out, "files", name))
		require.NoError(t, err)
		assert.Equal(t, want, string(data))
	}
}

func renderedServices(t *testing.T, dir string) map[string]map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, pack.ComposeFile))
	require.NoError(t, err)
	var doc renderedCompose
	require.NoError(t, yaml.Unmarshal(data, &doc))
	return doc.Services
}

package pack_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/pack"
)

// fakeDocker answers with fixed IDs and writes the "images" as small files.
type fakeDocker struct {
	dump   []byte
	saved  map[string][]string
	dumped bool
}

func (f *fakeDocker) ImageID(_ context.Context, ref string) (string, error) {
	return "sha256:" + hex64(ref[:1]), nil
}

func (f *fakeDocker) Save(_ context.Context, path string, refs []string) error {
	if f.saved == nil {
		f.saved = map[string][]string{}
	}
	f.saved[filepath.Base(path)] = refs
	return os.WriteFile(path, []byte(strings.Join(refs, "\n")), 0o600)
}

func (f *fakeDocker) Dump(context.Context, string, string, string, pack.Database) ([]byte, error) {
	f.dumped = true
	return f.dump, nil
}

func writeRun(t *testing.T) pack.Source {
	t.Helper()
	run := t.TempDir()
	files := map[string]string{
		"compose.yml":            systemCompose,
		"Caddyfile":              ":8080 {\n\treverse_proxy web:3000\n}\n",
		"recipe.yml":             "method: railpack\n",
		"published/model.json":   `{"schema_version":"1.1.0"}`,
		"published/blocked.json": "[]",
	}
	for name, content := range files {
		path := filepath.Join(run, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return pack.Source{
		ProjectSHA: strings.Repeat("1", 40), ToolVersion: "0.1.0",
		ComposeProject: "bunji-flar-1234", ComposeFile: filepath.Join(run, "compose.yml"), ProjectDir: run,
		Database:     &pack.Database{Service: "db", Engine: "postgres"},
		PublishedDir: filepath.Join(run, "published"), RecipeFile: filepath.Join(run, "recipe.yml"),
		ReplicaImage: "replica:dev", Deploy: []byte("version: 1\n"), KeyEnv: []string{"ANTHROPIC_API_KEY"},
	}
}

// T-EMP-01.1 (with a fake Docker) and T-EMP-01.2: the six components, the version and a hash per component.
func TestPackageHasTheSixComponents(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pkg")
	d := &fakeDocker{dump: []byte("CREATE TABLE users (id int);\n")}
	m, err := pack.Package(context.Background(), writeRun(t), out, d)
	if err != nil {
		t.Fatalf("package: %v", err)
	}
	if m.Version != "111111111111-0.1.0" {
		t.Errorf("version = %s", m.Version)
	}
	for i, c := range m.Components {
		if c.Name != manifest.Required[i] || c.SHA256 == "" {
			t.Errorf("component %d = %s, hash %q", i, c.Name, c.SHA256)
		}
	}
	if _, err := manifest.Verify(out); err != nil {
		t.Fatalf("verify: %v", err)
	}
	for _, f := range []string{"compose.yml", "images.tar", "replica.tar", "deploy.yml", "recipe.yml",
		"model/model.json", "data/bunji.sql", "files/Caddyfile", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
	if got := d.saved["images.tar"]; len(got) != 3 {
		t.Errorf("system images saved = %v", got)
	}
}

// T-EMP-03.1: no file of the package holds the key, even when the host has it.
func TestEMP03_1_PackageHasNoKey(t *testing.T) {
	const secret = "sk-test-SECRETO"
	t.Setenv("ANTHROPIC_API_KEY", secret)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := pack.Package(context.Background(), writeRun(t), out, &fakeDocker{dump: []byte("--\n")}); err != nil {
		t.Fatalf("package: %v", err)
	}
	matches := 0
	err := filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		matches += bytes.Count(data, []byte(secret))
		return nil
	})
	if err != nil || matches != 0 {
		t.Fatalf("matches of the key = %d, err = %v", matches, err)
	}
}

func TestPackageWithoutDatabaseWritesANote(t *testing.T) {
	src := writeRun(t)
	src.Database = nil
	out := filepath.Join(t.TempDir(), "pkg")
	d := &fakeDocker{}
	if _, err := pack.Package(context.Background(), src, out, d); err != nil {
		t.Fatalf("package: %v", err)
	}
	if d.dumped {
		t.Error("dumped a database the system does not have")
	}
	if _, err := os.Stat(filepath.Join(out, pack.DataDir, pack.NoDataFile)); err != nil {
		t.Errorf("no note: %v", err)
	}
}

func TestPackageRefusesANonEmptyFolder(t *testing.T) {
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := pack.Package(context.Background(), writeRun(t), out, &fakeDocker{}); !errors.Is(err, pack.ErrExists) {
		t.Fatalf("err = %v, want ErrExists", err)
	}
}

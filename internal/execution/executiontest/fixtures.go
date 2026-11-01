package executiontest

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// RepoRoot returns the root of the camtidev repository, found by walking up to go.mod.
func RepoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("executiontest: getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("executiontest: go.mod not found")
		}
		dir = parent
	}
}

// Fixture copies testdata/fixtures/<name> to a temporary directory and returns it, so a test can
// change its copy and check that the original is untouched.
func Fixture(t testing.TB, name string) string {
	t.Helper()
	src := filepath.Join(RepoRoot(t), "testdata", "fixtures", name)
	dst := filepath.Join(t.TempDir(), name)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm()) // containers read the copy with other users
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("executiontest: copy fixture %s: %v", name, err)
	}
	return dst
}

// RemoveImages removes the images tagged camtidev/<project>-* when the test ends.
func RemoveImages(t testing.TB, project string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, "docker", "images", "-q", "--filter",
			"reference=camtidev/"+project+"-*").Output()
		if err != nil || len(out) == 0 {
			return
		}
		args := append([]string{"image", "rm", "-f"}, strings.Fields(string(out))...)
		_ = exec.CommandContext(ctx, "docker", args...).Run()
	})
}

// RemoveProject removes, when the test ends, every container, network and volume of the compose
// project, whatever state the test left them in.
func RemoveProject(t testing.TB, project string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		filter := "label=com.docker.compose.project=" + project
		for _, kind := range []struct{ list, rm []string }{
			{[]string{"ps", "-aq"}, []string{"rm", "-f", "-v"}},
			{[]string{"network", "ls", "-q"}, []string{"network", "rm"}},
			{[]string{"volume", "ls", "-q"}, []string{"volume", "rm", "-f"}},
		} {
			out, err := exec.CommandContext(ctx, "docker", append(kind.list, "--filter", filter)...).Output()
			if err != nil || len(strings.Fields(string(out))) == 0 {
				continue
			}
			_ = exec.CommandContext(ctx, "docker", append(kind.rm, strings.Fields(string(out))...)...).Run()
		}
	})
}

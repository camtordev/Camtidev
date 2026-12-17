package pack_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/pack"
)

type fakeRuntime struct {
	ups     []pack.Project
	env     [][]string
	upErr   error
	states  []pack.ServiceState
	loaded  []string
	execOut string
}

func (f *fakeRuntime) Load(_ context.Context, tar string) error {
	f.loaded = append(f.loaded, filepath.Base(tar))
	return nil
}

func (f *fakeRuntime) Up(_ context.Context, p pack.Project, _ time.Duration) error {
	f.ups = append(f.ups, p)
	f.env = append(f.env, p.Env)
	return f.upErr
}

func (f *fakeRuntime) Status(context.Context, pack.Project) ([]pack.ServiceState, error) {
	return f.states, nil
}

func (f *fakeRuntime) Logs(_ context.Context, _ pack.Project, service string) ([]byte, error) {
	return []byte("log of " + service + "\n"), nil
}

func (f *fakeRuntime) Exec(context.Context, pack.Project, string, ...string) ([]byte, error) {
	return []byte(f.execOut), nil
}

func makePackage(t *testing.T, sha string) string {
	t.Helper()
	src := writeRun(t)
	src.ProjectSHA = strings.Repeat(sha, 40)
	src.Deploy = []byte("version: 1\npublic_url: http://localhost:8080\n")
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := pack.Package(context.Background(), src, out, &fakeDocker{dump: []byte("--\n")}); err != nil {
		t.Fatalf("package: %v", err)
	}
	return out
}

func always(bool) func(int) bool { return func(int) bool { return true } }

func TestDeployStartsAndPrintsTheLink(t *testing.T) {
	root := t.TempDir()
	rt := &fakeRuntime{execOut: "Token t1: http://localhost:8080/__bunji/enter?token=x\n"}
	d, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: makePackage(t, "a"), Root: root,
		PortFree: always(true)}, rt)
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	if d.Version != "aaaaaaaaaaaa-0.1.0" || d.Port != 8080 || !strings.Contains(d.Token, "enter?token=") {
		t.Errorf("deployment = %+v", d)
	}
	if !slices.Equal(rt.loaded, []string{"images.tar", "replica.tar"}) {
		t.Errorf("loaded = %v", rt.loaded)
	}
	if !slices.Contains(rt.env[0], "BUNJI_PORT=8080") || !slices.Contains(rt.env[0], "BUNJI_DEPLOY_DIR="+root) {
		t.Errorf("env = %v", rt.env[0])
	}
	if _, err := os.Stat(filepath.Join(root, "versions", d.Version, "manifest.json")); err != nil {
		t.Errorf("version folder: %v", err)
	}
}

// T-EMP-01.3 (deployer side): one byte changed in the model stops the deployment before anything starts.
func TestDeployRefusesAnAlteredPackage(t *testing.T) {
	pkg := makePackage(t, "a")
	path := filepath.Join(pkg, "model", "model.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[0] = ' '
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	rt := &fakeRuntime{}
	_, err = pack.Deploy(context.Background(), pack.DeployOptions{Package: pkg, Root: t.TempDir(),
		PortFree: always(true)}, rt)
	if !errors.Is(err, manifest.ErrIntegrity) || len(rt.ups) > 0 {
		t.Fatalf("err = %v, ups = %d", err, len(rt.ups))
	}
}

// T-EMP-04.3 (deployer side): an invalid deploy.yml names the field and starts nothing.
func TestDeployRefusesAnInvalidConfiguration(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "deploy.yml"), []byte("version: 1\nport: abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rt := &fakeRuntime{}
	_, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: makePackage(t, "a"), Root: root,
		PortFree: always(true)}, rt)
	if err == nil || !strings.Contains(err.Error(), "port") || len(rt.ups) > 0 {
		t.Fatalf("err = %v, ups = %d", err, len(rt.ups))
	}
}

func TestDeployWithABusyPortStartsNothing(t *testing.T) {
	root := t.TempDir()
	rt := &fakeRuntime{}
	_, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: makePackage(t, "a"), Root: root,
		PortFree: func(int) bool { return false }}, rt)
	if !errors.Is(err, pack.ErrPortBusy) || !strings.Contains(err.Error(), "bunji-replica") ||
		!strings.Contains(err.Error(), "8080") || len(rt.ups) > 0 {
		t.Fatalf("err = %v, ups = %d", err, len(rt.ups))
	}
	logs, _ := filepath.Glob(filepath.Join(root, "logs", "*", "deploy.log"))
	if len(logs) != 1 {
		t.Errorf("deploy.log = %v", logs)
	}
}

func TestDeployFailureNamesTheServiceAndKeepsItsLogs(t *testing.T) {
	root := t.TempDir()
	rt := &fakeRuntime{upErr: errors.New("container is unhealthy"), states: []pack.ServiceState{
		{Service: "web", State: "running"}, {Service: "bunji-replica", State: "running", Health: "unhealthy"}}}
	_, err := pack.Deploy(context.Background(), pack.DeployOptions{Package: makePackage(t, "a"), Root: root,
		PortFree: always(true)}, rt)
	if !errors.Is(err, pack.ErrUnhealthy) || !strings.Contains(err.Error(), "bunji-replica (running unhealthy)") ||
		strings.Contains(err.Error(), "web (") {
		t.Fatalf("err = %v", err)
	}
	logs, _ := filepath.Glob(filepath.Join(root, "logs", "*", "*.log"))
	if len(logs) != 3 {
		t.Errorf("logs = %v", logs)
	}
}

// HU-EMP-05: a new version keeps the configuration of the folder; a rollback starts the earlier version.
func TestUpgradeKeepsTheConfigurationAndRollbackReturns(t *testing.T) {
	root := t.TempDir()
	rt := &fakeRuntime{}
	ctx := context.Background()
	first := pack.DeployOptions{Package: makePackage(t, "a"), Root: root, PortFree: always(true)}
	v1, err := pack.Deploy(ctx, first, rt)
	if err != nil {
		t.Fatalf("v1: %v", err)
	}
	cfg := []byte("version: 1\nport: 9090\npublic_url: http://localhost:9090\n")
	if err := os.WriteFile(filepath.Join(root, "deploy.yml"), cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	v2, err := pack.Deploy(ctx, pack.DeployOptions{Package: makePackage(t, "b"), Root: root,
		PortFree: func(int) bool { return false }}, rt)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	if v2.Previous != v1.Version || v2.Port != 9090 || !slices.Contains(rt.env[1], "BUNJI_PORT=9090") {
		t.Errorf("v2 = %+v, env = %v", v2, rt.env[1])
	}
	if rt.ups[0].Name != rt.ups[1].Name {
		t.Errorf("a new version must replace the same compose project: %s, %s", rt.ups[0].Name, rt.ups[1].Name)
	}
	back, err := pack.Deploy(ctx, pack.DeployOptions{Root: root, Rollback: v1.Version}, rt)
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if back.Version != v1.Version || !strings.Contains(rt.ups[2].File, v1.Version) {
		t.Errorf("rollback = %+v, file = %s", back, rt.ups[2].File)
	}
	_, err = pack.Deploy(ctx, pack.DeployOptions{Root: root, Rollback: "nope"}, rt)
	if !errors.Is(err, pack.ErrNoVersion) {
		t.Errorf("rollback to an unknown version: %v", err)
	}
}

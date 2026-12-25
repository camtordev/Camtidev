package cli_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/cli"
	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/pack"
)

type fakePackager struct {
	res cli.PackageResult
	err error
	got cli.PackageRequest
}

func (f *fakePackager) Package(_ context.Context, req cli.PackageRequest) (cli.PackageResult, error) {
	f.got = req
	return f.res, f.err
}

// CA-REV-03.2: the package is made, with a warning that names the undecided pending items.
func TestPackageCommandWarnsAboutUndecidedItems(t *testing.T) {
	h := newHarness(t)
	p := &fakePackager{res: cli.PackageResult{Dir: "/tmp/pkg", Undecided: 2,
		Manifest: manifest.Manifest{Version: "abc-0.1.0"}}}
	h.deps.Packager, h.deps.ReplicaImage = p, "bunji-replica:dev"
	require.Equal(t, cli.ExitOK, h.run("package", "repo", "--out", "out"), h.stderr.String())
	assert.Contains(t, h.stdout.String(), "abc-0.1.0")
	assert.Contains(t, h.stderr.String(), "2")
	assert.Equal(t, cli.PackageRequest{Root: "repo", Out: "out", ReplicaImage: "bunji-replica:dev", Lang: "es"}, p.got)
}

func TestPackageCommandWithTheSystemDown(t *testing.T) {
	h := newHarness(t)
	h.deps.Packager = &fakePackager{err: fmt.Errorf("x: %w", pack.ErrNotRunning)}
	assert.Equal(t, cli.ExitUsage, h.run("package"))
	assert.Contains(t, h.stderr.String(), "--keep-running")
}

func TestDeployCommandPrintsTheLink(t *testing.T) {
	h := newHarness(t)
	var got pack.DeployOptions
	h.deps.Deployer = func(_ context.Context, o pack.DeployOptions) (pack.Deployment, error) {
		got = o
		return pack.Deployment{Version: "abc-0.1.0", Port: 8080, Token: "http://localhost:8080/__bunji/enter?token=t"},
			nil
	}
	require.Equal(t, cli.ExitOK, h.run("deploy", "pkg", "--dir", "d"), h.stderr.String())
	assert.Equal(t, pack.DeployOptions{Package: "pkg", Root: "d"}, got)
	assert.Contains(t, h.stdout.String(), "8080")
	assert.Contains(t, h.stdout.String(), "enter?token=t")
}

// CA-EMP-02.3 through the command: the failure names the component and is a usage error, not a crash.
func TestDeployCommandNamesTheComponent(t *testing.T) {
	h := newHarness(t)
	h.deps.Deployer = func(context.Context, pack.DeployOptions) (pack.Deployment, error) {
		return pack.Deployment{}, fmt.Errorf("%w: bunji-replica cannot publish port 8080", pack.ErrPortBusy)
	}
	assert.Equal(t, cli.ExitUsage, h.run("deploy", "pkg"))
	assert.Contains(t, h.stderr.String(), "bunji-replica")
	assert.Contains(t, h.stderr.String(), "8080")
}

func TestDeployCommandNeedsAPackageOrARollback(t *testing.T) {
	h := newHarness(t)
	h.deps.Deployer = func(context.Context, pack.DeployOptions) (pack.Deployment, error) {
		return pack.Deployment{}, errors.New("must not run")
	}
	assert.Equal(t, cli.ExitUsage, h.run("deploy"))
	assert.Equal(t, cli.ExitUsage, h.run("deploy", "pkg", "--rollback", "v1"))
}

// HU-EMP-01: the package whose sessions share MongoDB says it in the normal output, in the language of the command, and
// any other package does not. The warning comes from the manifest that the packager writes.
func TestPackageCommandWarnsAboutASharedMongoDB(t *testing.T) {
	shared := manifest.Manifest{Version: "abc", Components: []manifest.Component{{Name: manifest.ComponentData,
		Note: pack.MongoNote}}}
	for lang, want := range map[string]string{"es": "comparten un MongoDB", "en": "share one MongoDB"} {
		h := newHarness(t)
		h.deps.Packager = &fakePackager{res: cli.PackageResult{Manifest: shared}}
		require.Equal(t, cli.ExitOK, h.run("package", "--lang", lang), h.stderr.String())
		assert.Contains(t, h.stderr.String(), want)
	}
	h := newHarness(t)
	h.deps.Packager = &fakePackager{res: cli.PackageResult{Manifest: manifest.Manifest{Version: "abc"}}}
	require.Equal(t, cli.ExitOK, h.run("package"), h.stderr.String())
	assert.NotContains(t, h.stderr.String(), "MongoDB")
}

// HU-EMP-01, D-23: the package whose sessions share Redis says it too, in the language of the command.
func TestPackageCommandWarnsAboutASharedRedis(t *testing.T) {
	shared := manifest.Manifest{Version: "abc", Components: []manifest.Component{{Name: manifest.ComponentData,
		Note: pack.MongoNote + " " + pack.RedisNote}}}
	for lang, want := range map[string]string{"es": "comparten un Redis", "en": "share one Redis"} {
		h := newHarness(t)
		h.deps.Packager = &fakePackager{res: cli.PackageResult{Manifest: shared}}
		require.Equal(t, cli.ExitOK, h.run("package", "--lang", lang), h.stderr.String())
		assert.Contains(t, h.stderr.String(), want)
		assert.Contains(t, h.stderr.String(), "MongoDB")
	}
}

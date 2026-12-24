package pack_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/pack"
)

// CA-EMP-05.1: the same commit packaged again after a review is deployed too, next to the first one, which a rollback
// brings back; the same package twice stays one version.
func TestEMP05_1_SameVersionWithOtherContent(t *testing.T) {
	root, rt := t.TempDir(), &fakeRuntime{execOut: "link"}
	deploy := func(opts pack.DeployOptions) pack.Deployment {
		opts.Root, opts.PortFree = root, always(true)
		d, err := pack.Deploy(context.Background(), opts, rt)
		require.NoError(t, err)
		return d
	}
	src := writeRun(t)
	src.Deploy = []byte("version: 1\npublic_url: http://localhost:8080\n")
	build := func(dump string) string {
		out := filepath.Join(t.TempDir(), "pkg")
		_, err := pack.Package(context.Background(), src, out, &fakeDocker{dump: []byte(dump)})
		require.NoError(t, err)
		return out
	}
	first, second := build("-- one\n"), build("-- two\n")

	one, again, two := deploy(pack.DeployOptions{Package: first}), deploy(pack.DeployOptions{Package: first}),
		deploy(pack.DeployOptions{Package: second})

	assert.Equal(t, one.Version, again.Version)
	assert.True(t, strings.HasPrefix(two.Version, one.Version+"-"), two.Version)
	data, err := os.ReadFile(filepath.Join(root, "versions", two.Version, "data", "bunji.sql"))
	require.NoError(t, err)
	assert.Equal(t, "-- two\n", string(data))
	assert.Equal(t, one.Version, deploy(pack.DeployOptions{Rollback: one.Version}).Version)
}

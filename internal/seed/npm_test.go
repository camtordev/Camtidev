package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// CA-DAT-02.1, CA-DAT-02.2: the seed script of a Node project runs, unless config.yml has commands of its own.
func TestDAT02_1_SeedScriptOfPackageJSON(t *testing.T) {
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "package.json"),
		[]byte(`{"scripts":{"start":"node a.js","seed":"node seed.js"}}`), 0o600))
	for _, c := range []struct{ given, want []string }{{nil, []string{"npm run seed"}},
		{[]string{"node mine.js"}, []string{"node mine.js"}}} {
		sys := &fakeSystem{framework: "express"}
		_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: src,
			Commands: c.given})
		require.NoError(t, err)
		assert.Equal(t, c.want, sys.shell())
	}
}

package cli_test

import (
	"bytes"
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	i18nfiles "github.com/camtordev/camtidev/i18n"
	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/i18n"
)

// harness runs the CLI against in-memory outputs.
type harness struct {
	t      *testing.T
	deps   cli.Deps
	stdout *bytes.Buffer
	stderr *bytes.Buffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	h.deps = cli.Deps{Out: h.stdout, Err: h.stderr, Translator: realCatalog(t), Lang: "es"}
	return h
}

// run executes the CLI with args and returns its exit code.
func (h *harness) run(args ...string) cli.ExitCode {
	h.t.Helper()
	h.stdout.Reset()
	h.stderr.Reset()
	return cli.New(h.deps).Run(context.Background(), args)
}

// realCatalog loads the translations shipped in i18n/.
func realCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	catalog, err := i18n.New(i18nfiles.Files())
	require.NoError(t, err)
	return catalog
}

// catalogWithPT loads the shipped translations plus a test-only Portuguese file.
func catalogWithPT(t *testing.T) *i18n.Catalog {
	t.Helper()
	fsys := fstest.MapFS{}
	require.NoError(t, fs.WalkDir(i18nfiles.Files(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(i18nfiles.Files(), path)
		fsys[path] = &fstest.MapFile{Data: data}
		return err
	}))
	fsys["pt.yaml"] = &fstest.MapFile{Data: []byte("cli.cmd.status.short: Mostra o estado da última execução\n")}
	catalog, err := i18n.New(fsys)
	require.NoError(t, err)
	return catalog
}

//go:build integration

package ingest_test

import (
	"bytes"
	"context"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/ingest/ingesttest"
)

// fixtureCopy commits a copy of the fixture F-LAR in a new repository.
func fixtureCopy(t *testing.T) (*ingesttest.Repo, string) {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "fixtures", "f-lar")
	r := ingesttest.NewRepo(t)
	require.NoError(t, filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(src, path)
		r.Write(filepath.ToSlash(rel), string(data))
		return nil
	}))
	return r, r.Commit("f-lar")
}

func remoteIngest(t *testing.T, src ingest.Source) (ingest.Identity, string, error) {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "workspace", "ingest", "src")
	id, err := newIngestor(t).Materialize(context.Background(), src, dst)
	return id, dst, err
}

// TestCLI02_1_CommitOfARemote covers T-CLI-02.1 (CA-CLI-02.1): a URL and a SHA give that commit.
func TestCLI02_1_CommitOfARemote(t *testing.T) {
	r, sha := fixtureCopy(t)
	url := ingesttest.NewGitServer(t, nil).AddRepo(t, "f-lar", r)
	r.Write("app/after.php", "<?php // later commit\n")
	r.Commit("later")

	id, dst, err := remoteIngest(t, ingest.Source{URL: url, Ref: sha})

	require.NoError(t, err)
	assert.Equal(t, sha, id.SHA)
	assert.Equal(t, ingest.ModeCommit, id.Mode)
	assert.True(t, id.Reproducible)
	local := ingesttest.Tree(t, dst)
	assert.NotContains(t, local, "app/after.php")
	assert.Equal(t, read(t, filepath.Join("..", "..", "testdata", "fixtures", "f-lar", "artisan")),
		read(t, filepath.Join(dst, "artisan")))
	assert.Equal(t, ingest.NormalizeRepoURL(url), id.RepoID)
}

// TestCLI02_2_BranchAndTagResolveToSHA covers T-CLI-02.2 (CA-CLI-02.2).
func TestCLI02_2_BranchAndTagResolveToSHA(t *testing.T) {
	r, sha := fixtureCopy(t)
	r.Git("tag", "-a", "v1", "-m", "release")
	r.Write("app/next.php", "<?php // next\n")
	next := r.Commit("next")
	url := ingesttest.NewGitServer(t, nil).AddRepo(t, "f-lar", r)

	for ref, want := range map[string]string{"main": next, "v1": sha} {
		id, _, err := remoteIngest(t, ingest.Source{URL: url, Ref: ref})
		require.NoError(t, err, ref)
		assert.Equal(t, ref, id.Ref)
		assert.Equal(t, want, id.SHA, ref)
	}
}

// TestCLI02_3_CredentialsFromHelperAreNotPersisted covers T-CLI-02.3 (CA-CLI-02.3): a private repository is
// cloned with the credentials of the git helper, and no file of the tool holds them.
func TestCLI02_3_CredentialsFromHelperAreNotPersisted(t *testing.T) {
	const password = "s3cr3t-pass-9f2c"
	r, sha := fixtureCopy(t)
	server := ingesttest.NewGitServer(t, &ingesttest.Auth{User: "dev", Password: password})
	url := server.AddRepo(t, "f-prv", r)
	home := t.TempDir()
	creds := filepath.Join(home, "git-credentials")
	host := strings.TrimPrefix(server.URL, "http://")
	require.NoError(t, os.WriteFile(creds, []byte("http://dev:"+password+"@"+host+"\n"), 0o600))
	cfg := filepath.Join(home, "gitconfig")
	require.NoError(t, os.WriteFile(cfg, []byte("[credential]\n\thelper = store --file="+creds+"\n"), 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	scratch := filepath.Join(t.TempDir(), "scratch")
	ing, err := ingest.New(ingest.Options{ToolVersion: "test-1", ScratchRoot: scratch})
	require.NoError(t, err)
	workspace := t.TempDir()

	id, err := ing.Materialize(context.Background(), ingest.Source{URL: url, Ref: sha}, filepath.Join(workspace, "src"))

	require.NoError(t, err)
	assert.Equal(t, sha, id.SHA)
	for _, root := range []string{workspace, scratch} {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, rerr := os.ReadFile(path)
			require.NoError(t, rerr)
			assert.False(t, bytes.Contains(data, []byte(password)), "the password is in %s", path)
			return nil
		}))
	}
}

// TestCLI02_4_UnknownReferenceNamesIt covers T-CLI-02.4 (CA-CLI-02.4).
func TestCLI02_4_UnknownReferenceNamesIt(t *testing.T) {
	r, _ := fixtureCopy(t)
	url := ingesttest.NewGitServer(t, nil).AddRepo(t, "f-lar", r)
	missing := strings.Repeat("ab", 20)

	for _, ref := range []string{missing, "no-such-branch"} {
		_, dst, err := remoteIngest(t, ingest.Source{URL: url, Ref: ref})

		require.ErrorIs(t, err, ingest.ErrRefNotFound, ref)
		assert.Contains(t, err.Error(), ref)
		assert.NoDirExists(t, dst)
	}
}

// TestCLI02_5_NetworkAndAuthenticationAreDistinct covers T-CLI-02.5 (CA-CLI-02.5).
func TestCLI02_5_NetworkAndAuthenticationAreDistinct(t *testing.T) {
	r, sha := fixtureCopy(t)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := "http://" + lis.Addr().String() + "/x.git"
	require.NoError(t, lis.Close())
	private := ingesttest.NewGitServer(t, &ingesttest.Auth{User: "dev", Password: "pw"}).AddRepo(t, "f-prv", r)

	_, _, netErr := remoteIngest(t, ingest.Source{URL: closed, Ref: "main"})
	_, _, authErr := remoteIngest(t, ingest.Source{URL: private, Ref: "main"})
	_, _, authSHA := remoteIngest(t, ingest.Source{URL: private, Ref: sha})

	require.ErrorIs(t, netErr, ingest.ErrNetwork)
	require.NotErrorIs(t, netErr, ingest.ErrAuth)
	require.ErrorIs(t, authErr, ingest.ErrAuth)
	require.NotErrorIs(t, authErr, ingest.ErrNetwork)
	require.ErrorIs(t, authSHA, ingest.ErrAuth)
}

// TestCLI02_InvalidRemoteSources checks the validation of URL and reference.
func TestCLI02_InvalidRemoteSources(t *testing.T) {
	ing := newIngestor(t)
	for name, src := range map[string]ingest.Source{
		"no ref":   {URL: "http://127.0.0.1:1/x.git"},
		"url+path": {URL: "http://127.0.0.1:1/x.git", Path: ".", Ref: "main"},
		"dash ref": {URL: "http://127.0.0.1:1/x.git", Ref: "--upload-pack=x"},
		"dash url": {URL: "--upload-pack=x", Ref: "main"},
	} {
		_, err := ing.Identify(context.Background(), src)
		require.ErrorIs(t, err, ingest.ErrInvalidSource, name)
	}
}

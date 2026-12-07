//go:build integration

package cli_test

import (
	"bytes"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/llm"
)

// TestCLI01_1_KeyNeverReachesFilesOrLogs covers T-CLI-01.1 (CA-CLI-01.1): with the key in the environment, a
// complete generate over F-CMP validates it against the (simulated) provider and leaves no trace of it in any
// file of the workspace or of the repository, nor in what the command prints.
func TestCLI01_1_KeyNeverReachesFilesOrLogs(t *testing.T) {
	const secret = "sk-test-SECRETO"
	srv := newProviderServer(t, http.StatusOK, openAIOK)
	t.Setenv("CAMTI_SECRET_KEY", secret)
	cfg := "version: 1\nllm:\n  provider: openai\n  model: m\n  base_url: " + srv.URL + "/v1\n" +
		"  api_key_env: CAMTI_SECRET_KEY\n"
	repo := fixtureRepo(t, "f-cmp", cfg, nil)
	cache := t.TempDir()
	h := sandboxGenerate(t, cache)
	h.deps.CheckLLM = cli.LLMCheck(llm.Deps{})

	code := h.run("generate", "--path", repo, "--json")

	require.Equal(t, cli.ExitOK, code, h.stderr.String())
	require.NotEmpty(t, srv.requests(), "the key was validated against the provider")
	assert.FileExists(t, filepath.Join(decodeGenerate(t, h).Workspace, "execution", "recipe.yml"),
		"the run went through the pipeline, so there is a workspace to search")
	assert.NotContains(t, h.stdout.String()+h.stderr.String(), secret, "command output")
	for _, root := range []string{cache, repo} {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Base(filepath.Dir(path)) == ".git" {
				return err
			}
			data, readErr := os.ReadFile(path)
			if readErr == nil {
				assert.False(t, bytes.Contains(data, []byte(secret)), "the key is in %s", path)
			}
			return nil
		}))
	}
}

package config_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/llm/llmtest"
)

const validFile = `version: 1
language: en
llm:
  provider: anthropic
  model: strong-model
  fast_model: fast-model
  api_key_env: MY_LLM_KEY
budget:
  run_tokens: 100000
  stage_tokens:
    explore: 20000
roles:
  - name: admin
    users:
      - login: admin@example.test
        password: demo
exclude_paths: [/logout, /admin/danger]
seed:
  commands: ["php artisan db:seed"]
  rows_per_table: {contacts: 50}
env:
  APP_ENV: local
processes:
  - name: queue
    command: php artisan queue:work
explore:
  max_states: 200
  timeout_minutes: 30
`

func TestCLI04_ValidFileApplied(t *testing.T) {
	t.Run("CA-CLI-04.1 valid values are decoded", func(t *testing.T) {
		loaded, err := config.Parse([]byte(validFile))
		require.NoError(t, err)
		assert.Empty(t, loaded.Warnings)
		c := loaded.Config
		assert.Equal(t, "en", c.Language)
		assert.Equal(t, config.LLM{Provider: "anthropic", Model: "strong-model", FastModel: "fast-model",
			APIKeyEnv: "MY_LLM_KEY"}, c.LLM)
		assert.Equal(t, int64(100000), c.Budget.RunTokens)
		assert.Equal(t, map[string]int64{"explore": 20000}, c.Budget.StageTokens)
		assert.Equal(t, []config.Role{{Name: "admin", Users: []config.User{{Login: "admin@example.test",
			Password: "demo"}}}}, c.Roles)
		assert.Equal(t, []string{"/logout", "/admin/danger"}, c.ExcludePaths)
		assert.Equal(t, []string{"php artisan db:seed"}, c.Seed.Commands)
		assert.Equal(t, map[string]int64{"contacts": 50}, c.Seed.RowsPerTable)
		assert.Equal(t, map[string]string{"APP_ENV": "local"}, c.Env)
		assert.Equal(t, []config.Process{{Name: "queue", Command: "php artisan queue:work"}}, c.Processes)
		assert.Equal(t, config.Explore{MaxStates: 200, TimeoutMinutes: 30}, c.Explore)
	})
	t.Run("CA-CLI-04.1 the llm section maps to the gateway configuration", func(t *testing.T) {
		loaded, err := config.Parse([]byte(validFile))
		require.NoError(t, err)
		got := loaded.Config.LLMConfig()
		assert.Equal(t, "strong-model", got.Model)
		assert.Equal(t, "fast-model", got.FastModel)
		assert.Equal(t, "MY_LLM_KEY", got.APIKeyEnv)
		assert.Equal(t, int64(100000), got.Budget.RunTokens)
	})
}

func TestCLI04_InvalidTypeReportsLineAndField(t *testing.T) {
	t.Run("T-CLI-04.2 invalid type on line 7", func(t *testing.T) {
		data := "version: 1\n" +
			"llm:\n" +
			"  provider: openai\n" +
			"  model: gpt-x\n" +
			"budget:\n" +
			"  stage_tokens: {}\n" +
			"  run_tokens: many\n"
		_, err := config.Parse([]byte(data))
		require.ErrorIs(t, err, config.ErrInvalid)
		var ve *config.ValidationError
		require.True(t, errors.As(err, &ve))
		require.Len(t, ve.Issues, 1)
		assert.Equal(t, 7, ve.Issues[0].Line)
		assert.Equal(t, "budget.run_tokens", ve.Issues[0].Field)
		assert.Contains(t, err.Error(), "line 7, field budget.run_tokens")
	})
}

func TestCLI04_OtherErrors(t *testing.T) {
	tests := []struct {
		name, data, field string
		line              int
	}{
		{"missing required model", "version: 1\nllm:\n  provider: openai\n", "llm.model", 2},
		{"missing llm section", "version: 1\n", "llm", 1},
		{"wrong version", "version: 2\nllm: {provider: openai, model: m}\n", "version", 1},
		{"item in a list", "version: 1\nllm: {provider: openai, model: m}\nroles:\n  - name: admin\n" +
			"    users:\n      - login: 5\n        password: x\n", "roles[0].users[0].login", 6},
		{"env value not a string", "version: 1\nllm: {provider: openai, model: m}\nenv:\n  A: [x]\n", "env.A", 4},
		{"duplicated field", "version: 1\nversion: 1\n", "version", 2},
		{"yaml syntax", "version: 1\nllm: [\n", "", 2},
		{"bad key variable", "version: 1\nllm:\n  provider: openai\n  model: m\n  api_key_env: sk-abc\n",
			"llm.api_key_env", 5},
		{"unknown granularity", "version: 1\nllm: {provider: openai, model: m}\nexplore:\n  granularity: medium\n",
			"explore.granularity", 4},
	}
	for _, tc := range tests {
		t.Run("CA-CLI-04.2 "+tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.data))
			var ve *config.ValidationError
			require.True(t, errors.As(err, &ve), "error: %v", err)
			require.NotEmpty(t, ve.Issues)
			assert.Equal(t, tc.line, ve.Issues[0].Line, ve.Error())
			assert.Equal(t, tc.field, ve.Issues[0].Field, ve.Error())
		})
	}
}

func TestCLI04_UnknownFieldWarns(t *testing.T) {
	t.Run("T-CLI-04.3 foo: 1 is a warning naming foo", func(t *testing.T) {
		loaded, err := config.Parse([]byte("version: 1\nllm: {provider: openai, model: m}\nfoo: 1\n"))
		require.NoError(t, err)
		require.Len(t, loaded.Warnings, 1)
		assert.Equal(t, config.Warning{Kind: config.WarningUnknownField, Field: "foo", Line: 3}, loaded.Warnings[0])
	})
	t.Run("CA-CLI-04.3 nested unknown field", func(t *testing.T) {
		loaded, err := config.Parse([]byte("version: 1\nllm:\n  provider: openai\n  model: m\n  temperature: 1\n"))
		require.NoError(t, err)
		require.Len(t, loaded.Warnings, 1)
		assert.Equal(t, config.Warning{Kind: config.WarningUnknownField, Field: "llm.temperature", Line: 5},
			loaded.Warnings[0])
	})
}

func TestCLI04_SecretValueWarns(t *testing.T) {
	t.Run("T-CLI-04.4 sk- value is a secret warning", func(t *testing.T) {
		data := "version: 1\nllm: {provider: openai, model: m}\nenv:\n  OPENAI_KEY: sk-test-SECRETO123\n"
		loaded, err := config.Parse([]byte(data))
		require.NoError(t, err)
		require.Len(t, loaded.Warnings, 1)
		assert.Equal(t, config.Warning{Kind: config.WarningSecret, Field: "env.OPENAI_KEY", Line: 4},
			loaded.Warnings[0])
		assert.NotContains(t, loaded.Warnings[0].String(), "sk-test", "the warning never repeats the secret")
	})
	t.Run("CA-CLI-04.4 credentials in a URL", func(t *testing.T) {
		data := "version: 1\nllm: {provider: openai, model: m}\nenv:\n  DB_URL: postgres://u:p4ss@db/app\n"
		loaded, err := config.Parse([]byte(data))
		require.NoError(t, err)
		require.Len(t, loaded.Warnings, 1)
		assert.Equal(t, config.WarningSecret, loaded.Warnings[0].Kind)
	})
	t.Run("CA-CLI-04.4 test passwords and key variable names are not secrets", func(t *testing.T) {
		loaded, err := config.Parse([]byte(validFile))
		require.NoError(t, err)
		assert.Empty(t, loaded.Warnings)
	})
}

func TestCLI01_FastModelFallback(t *testing.T) {
	t.Run("T-CLI-01.7 config.yml without fast_model: exploration uses llm.model", func(t *testing.T) {
		loaded, err := config.Parse([]byte("version: 1\nllm:\n  provider: openai\n  model: strong-model\n"))
		require.NoError(t, err)
		cfg := loaded.Config
		assert.Equal(t, "strong-model", cfg.ModelFor(llm.TierFast))

		provider := llmtest.NewProvider("fake", llmtest.NewClock(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)))
		provider.On("sys", "explore", llmtest.Text("ok"))
		gw, err := llm.New(cfg.LLMConfig(), llm.Deps{Provider: provider})
		require.NoError(t, err)
		resp, err := gw.Complete(context.Background(), llm.Request{Stage: "explore", Tier: llm.TierFast,
			System: "sys", Messages: []llm.Message{{Role: llm.RoleUser, Content: "explore"}}})
		require.NoError(t, err)
		assert.Equal(t, "strong-model", resp.Model)
		assert.Equal(t, "strong-model", provider.Calls()[0].Model)
	})
	t.Run("CA-CLI-01.7 fast_model set is used for the fast tier only", func(t *testing.T) {
		loaded, err := config.Parse([]byte(validFile))
		require.NoError(t, err)
		assert.Equal(t, "fast-model", loaded.Config.ModelFor(llm.TierFast))
		assert.Equal(t, "strong-model", loaded.Config.ModelFor(llm.TierStrong))
	})
}

func TestLoad(t *testing.T) {
	t.Run("missing file gives defaults", func(t *testing.T) {
		loaded, err := config.Load(filepath.Join(t.TempDir(), "absent.yml"))
		require.NoError(t, err)
		assert.False(t, loaded.Found)
		assert.Equal(t, config.Default(), loaded.Config)
	})
	t.Run("existing file is read", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, config.Dir), 0o750))
		require.NoError(t, os.WriteFile(config.Path(root), []byte(validFile), 0o600))
		loaded, err := config.Load(config.Path(root))
		require.NoError(t, err)
		assert.True(t, loaded.Found)
		assert.Equal(t, "strong-model", loaded.Config.LLM.Model)
	})
	t.Run("default key variable per provider", func(t *testing.T) {
		loaded, err := config.Parse([]byte("version: 1\nllm: {provider: anthropic, model: m}\n"))
		require.NoError(t, err)
		assert.Equal(t, config.DefaultAnthropicKeyEnv, loaded.Config.LLM.APIKeyEnv)
		assert.Equal(t, config.DefaultLanguage, loaded.Config.Language)
	})
}

func TestHash(t *testing.T) {
	a, err := config.Parse([]byte(validFile))
	require.NoError(t, err)
	b, err := config.Parse([]byte("# same content, other layout\n" + validFile))
	require.NoError(t, err)
	assert.Equal(t, a.Config.Hash(), b.Config.Hash(), "comments and layout do not change the canonical hash")
	b.Config.ExcludePaths = append(b.Config.ExcludePaths, "/other")
	assert.NotEqual(t, a.Config.Hash(), b.Config.Hash())
	assert.Len(t, a.Config.Hash(), 64)
}

func TestSchemaCopyInSync(t *testing.T) {
	published, err := os.ReadFile(filepath.Join("..", "..", "schemas", "config.schema.json"))
	require.NoError(t, err)
	assert.Equal(t, string(published), string(config.Schema()),
		"internal/config/config.schema.json must be a copy of schemas/config.schema.json")
}

// TestLimits_MaxRepoBytes checks the default and the configured repository size limit (HU-ING-04).
func TestLimits_MaxRepoBytes(t *testing.T) {
	assert.Equal(t, int64(500)<<20, config.Default().MaxRepoBytes())
	c := config.Default()
	c.Limits.MaxRepoMB = 2
	assert.Equal(t, int64(2)<<20, c.MaxRepoBytes())
	assert.Equal(t, config.Default().Hash(), c.Hash(), "the limit does not change the analysis key")
}

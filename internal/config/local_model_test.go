package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/config"
)

// HU-CLI-01 (encargo final, tareas 8 y 9): a model of this machine needs no key variable of its own, its limit of each
// request is set in seconds, and with llm.agent auto it only chooses.
func TestCLI01_LocalModel(t *testing.T) {
	l, err := config.Parse([]byte("version: 1\nllm:\n  provider: openai\n  base_url: http://localhost:11434/v1\n" +
		"  model: qwen3:4b\n  timeout_seconds: 900\n  agent: auto\n"))
	require.NoError(t, err)
	cfg := l.Config.LLMConfig()
	assert.Equal(t, 900*time.Second, cfg.Retry.AttemptTimeout)
	assert.False(t, cfg.FreeAgent())

	l, err = config.Parse([]byte("version: 1\nllm:\n  provider: openai\n  base_url: http://localhost:11434/v1\n" +
		"  model: qwen3:4b\n  agent: always\n"))
	require.NoError(t, err)
	assert.True(t, l.Config.LLMConfig().FreeAgent())

	_, err = config.Parse([]byte("version: 1\nllm:\n  provider: openai\n  model: m\n  agent: sometimes\n"))
	require.Error(t, err)
}

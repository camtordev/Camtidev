package cli

import (
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/config"
)

// deployDoc is the default deploy.yml of a package (schemas/replica.schema.json).
type deployDoc struct {
	Version   int        `yaml:"version"`
	Language  string     `yaml:"language,omitempty"`
	PublicURL string     `yaml:"public_url"`
	Port      int        `yaml:"port"`
	LLM       *deployLLM `yaml:"llm,omitempty"`
}

type deployLLM struct {
	Provider  string `yaml:"provider"`
	Model     string `yaml:"model"`
	FastModel string `yaml:"fast_model,omitempty"`
	BaseURL   string `yaml:"base_url,omitempty"`
	APIKeyEnv string `yaml:"api_key_env,omitempty"`
}

const deployHeader = "# Deployment of the replica (schemas/replica.schema.json).\n" +
	"# bunji deploy copies this file once to the\n" +
	"# deployment folder; later versions keep the copy you edit there. The key of the LLM never goes here:\n" +
	"# only the name of the variable that holds it on the server.\n"

// defaultDeploy is deploy.yml with the language of the CLI and the LLM of config.yml; it never holds the key.
func defaultDeploy(lang string, c config.LLM) []byte {
	doc := deployDoc{Version: 1, Language: lang, PublicURL: "http://localhost:8080", Port: 8080}
	if c.Provider != "" && c.Model != "" {
		doc.LLM = &deployLLM{Provider: c.Provider, Model: c.Model, FastModel: c.FastModel, BaseURL: c.BaseURL,
			APIKeyEnv: c.APIKeyEnv}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return []byte(deployHeader + "version: 1\n")
	}
	return append([]byte(deployHeader), out...)
}

// keyEnv lists the variables that may hold the key on the server: the one of config.yml and the defaults.
func keyEnv(c config.LLM) []string {
	env := []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY"}
	if c.APIKeyEnv != "" && !strings.EqualFold(c.APIKeyEnv, env[0]) && !strings.EqualFold(c.APIKeyEnv, env[1]) {
		env = append(env, c.APIKeyEnv)
	}
	return env
}

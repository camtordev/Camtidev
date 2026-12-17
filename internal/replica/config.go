package replica

import (
	"bytes"
	_ "embed" // The schema is embedded to validate without reading the repository at run time.
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/telemetry"
)

// Copy of schemas/replica.schema.json; a test keeps them identical.
//
//go:embed config.schema.json
var configSchemaJSON []byte

// Defaults of the deployment configuration.
const (
	DefaultLanguage          = "es"
	DefaultStateDB           = "replica.db"
	DefaultRequestsPerMinute = 600
	DefaultAPIKeyEnv         = "ANTHROPIC_API_KEY"
)

// ErrInvalidConfig reports a deployment configuration that does not satisfy its schema.
var ErrInvalidConfig = errors.New("replica: invalid configuration")

// Config is the deployment configuration of bunji-replica serve. It never holds a secret, only
// the names of the environment variables that hold them.
type Config struct {
	Version   int    `yaml:"version"`
	Language  string `yaml:"language"`
	PublicURL string `yaml:"public_url"`
	// StateDB is the SQLite file of tokens and sessions, resolved against the file folder by Load.
	StateDB string    `yaml:"state_db"`
	Role    string    `yaml:"role"`
	Access  AccessCfg `yaml:"access"`
	LLM     *LLMCfg   `yaml:"llm"`
	// Port is the host port of the deployment (HU-EMP-04); bunji deploy publishes the replica on it.
	Port int `yaml:"port"`
	// MaxSessions is the maximum of simultaneous sessions; 0 means no limit (HU-REP-05).
	MaxSessions int `yaml:"max_sessions"`
	// IdleTimeout ends a session after this inactivity, such as "30m" (HU-REP-06).
	IdleTimeout string `yaml:"idle_timeout"`
	// Agent limits the questions to the agent (HU-EMP-04).
	Agent AgentCfg `yaml:"agent"`
	// GVisor runs the session containers with runsc (HU-REP-11).
	GVisor bool `yaml:"gvisor"`
}

// AgentCfg limits the questions to the agent; 0 means no limit.
type AgentCfg struct {
	QuestionsPerSession int `yaml:"questions_per_session"`
	QuestionsPerDay     int `yaml:"questions_per_day"`
}

// DefaultPort is the host port of a deployment without port.
const DefaultPort = 8080

// BasePath returns the path of PublicURL without the trailing slash, such as "/demo"; empty for the root.
func (c Config) BasePath() string {
	u, err := url.Parse(c.PublicURL)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(u.Path, "/")
}

// AccessCfg limits the access to the replica (ADR-027).
type AccessCfg struct {
	// RequestsPerMinute is the rate limit per token (CA-REP-10.3).
	RequestsPerMinute int `yaml:"requests_per_minute"`
	// Burst is how many requests may arrive at once; it defaults to RequestsPerMinute.
	Burst int `yaml:"burst"`
	// CookieSecure marks the session cookie Secure, for replicas served over HTTPS.
	CookieSecure bool `yaml:"cookie_secure"`
	// BasicAuth, when set, also requires a user and password (CA-REP-10.4).
	BasicAuth *BasicAuthCfg `yaml:"basic_auth"`
}

// BasicAuthCfg is the optional basic authentication; the password comes from an environment variable.
type BasicAuthCfg struct {
	User        string `yaml:"user"`
	PasswordEnv string `yaml:"password_env"`
}

// LLMCfg is the LLM of the agent; the key comes only from the variable named in APIKeyEnv.
type LLMCfg struct {
	Provider  string `yaml:"provider"`
	Model     string `yaml:"model"`
	FastModel string `yaml:"fast_model"`
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`
	// Prices are the prices per million tokens by model, for the estimated cost (CA-OBS-01.3).
	Prices telemetry.Pricing `yaml:"prices"`
}

// LoadConfig reads, validates and completes the configuration at path.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("replica: read config: %w", err)
	}
	cfg, err := ParseConfig(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if !filepath.IsAbs(cfg.StateDB) {
		cfg.StateDB = filepath.Join(filepath.Dir(path), cfg.StateDB)
	}
	return cfg, nil
}

// ParseConfig validates YAML against the schema and applies the defaults.
func ParseConfig(data []byte) (Config, error) {
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	if err := validateConfig(doc); err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return cfg.withDefaults(), nil
}

func (c Config) withDefaults() Config {
	if c.Language == "" {
		c.Language = DefaultLanguage
	}
	if c.StateDB == "" {
		c.StateDB = DefaultStateDB
	}
	if c.Access.RequestsPerMinute == 0 {
		c.Access.RequestsPerMinute = DefaultRequestsPerMinute
	}
	if c.Access.Burst == 0 {
		c.Access.Burst = c.Access.RequestsPerMinute
	}
	if c.LLM != nil && c.LLM.APIKeyEnv == "" {
		c.LLM.APIKeyEnv = DefaultAPIKeyEnv
		if c.LLM.Provider == "openai" {
			c.LLM.APIKeyEnv = "OPENAI_API_KEY"
		}
	}
	c.PublicURL = strings.TrimSuffix(c.PublicURL, "/")
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	return c
}

func validateConfig(doc any) error {
	raw, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(configSchemaJSON))
	if err != nil {
		return fmt.Errorf("replica: config schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("replica.schema.json", schemaDoc); err != nil {
		return fmt.Errorf("replica: config schema: %w", err)
	}
	sch, err := c.Compile("replica.schema.json")
	if err != nil {
		return fmt.Errorf("replica: config schema: %w", err)
	}
	if err := sch.Validate(inst); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return nil
}

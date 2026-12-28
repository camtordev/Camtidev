package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/camtordev/bunji/internal/llm"
)

// Location of the configuration file inside the dev repository.
const (
	// Dir is the Bunji directory at the repository root.
	Dir = ".bunji"
	// FileName is the name of the configuration file inside Dir.
	FileName = "config.yml"
	// FormatVersion is the only version accepted in the version field.
	FormatVersion = 1
	// DefaultLanguage is used when language is absent.
	DefaultLanguage = "es"
)

// Default environment variables of the API key per provider, used when llm.api_key_env is absent.
const (
	DefaultAnthropicKeyEnv = "ANTHROPIC_API_KEY"
	DefaultOpenAIKeyEnv    = "OPENAI_API_KEY"
)

// Sentinel errors of the package. Callers match them with errors.Is.
var (
	// ErrInvalid reports a configuration file that does not satisfy the schema; see *ValidationError.
	ErrInvalid = errors.New("config: invalid configuration")
	// ErrRead reports a configuration file that exists but cannot be read.
	ErrRead = errors.New("config: cannot read configuration")
)

// Config is the decoded content of config.yml.
type Config struct {
	Version      int               `yaml:"version" json:"version"`
	Language     string            `yaml:"language" json:"language"`
	LLM          LLM               `yaml:"llm" json:"llm"`
	Budget       Budget            `yaml:"budget" json:"budget"`
	Roles        []Role            `yaml:"roles" json:"roles"`
	ExcludePaths []string          `yaml:"exclude_paths" json:"exclude_paths"`
	Seed         Seed              `yaml:"seed" json:"seed"`
	Env          map[string]string `yaml:"env" json:"env"`
	Processes    []Process         `yaml:"processes" json:"processes"`
	Explore      Explore           `yaml:"explore" json:"explore"`
	// Limits is left out of the canonical form: a different limit does not change what the analysis produces.
	Limits Limits `yaml:"limits" json:"-"`
}

// LLM is the llm section: provider, models and the name of the key variable (never the key).
type LLM struct {
	Provider  string `yaml:"provider" json:"provider"`
	Model     string `yaml:"model" json:"model"`
	FastModel string `yaml:"fast_model" json:"fast_model"`
	BaseURL   string `yaml:"base_url" json:"base_url"`
	APIKeyEnv string `yaml:"api_key_env" json:"api_key_env"`
	// TimeoutSeconds bounds each request; 0 is 2 minutes, or 10 for a server of the own machine.
	TimeoutSeconds int `yaml:"timeout_seconds" json:"timeout_seconds"`
	// Agent is auto, always or never: whether the free agent is used (auto: not with a local model).
	Agent string `yaml:"agent" json:"agent"`
}

// Budget limits the input plus output tokens of the run and of each stage; 0 means unlimited.
type Budget struct {
	RunTokens   int64            `yaml:"run_tokens" json:"run_tokens"`
	StageTokens map[string]int64 `yaml:"stage_tokens" json:"stage_tokens"`
}

// Role is an application role with its test users.
type Role struct {
	Name  string `yaml:"name" json:"name"`
	Users []User `yaml:"users" json:"users"`
}

// User is a test user of a role.
type User struct {
	Login    string `yaml:"login" json:"login"`
	Password string `yaml:"password" json:"password"`
	// TOTPSecret is the base32 secret seeded for the user when the application asks for a TOTP code (HU-SIM-04).
	TOTPSecret string `yaml:"totp_secret,omitempty" json:"totp_secret,omitempty"`
}

// Seed lists the seed commands and the rows to generate per table.
type Seed struct {
	Commands     []string         `yaml:"commands" json:"commands"`
	RowsPerTable map[string]int64 `yaml:"rows_per_table" json:"rows_per_table"`
}

// Process is a process declared by the dev, such as a queue worker.
type Process struct {
	Name    string `yaml:"name" json:"name"`
	Command string `yaml:"command" json:"command"`
}

// Explore holds the exploration limits; 0 means the stage default.
type Explore struct {
	MaxStates      int `yaml:"max_states" json:"max_states"`
	TimeoutMinutes int `yaml:"timeout_minutes" json:"timeout_minutes"`
	// Granularity is "fine" or "coarse": which clicks give new states (HU-EXP-02); empty is fine.
	Granularity string `yaml:"granularity" json:"granularity"`
}

// DefaultMaxRepoMB is the repository size limit when limits.max_repo_mb is absent.
const DefaultMaxRepoMB = 500

// Limits holds the resource limits of the run.
type Limits struct {
	// MaxRepoMB is the largest repository to copy, in MB; 0 means the default (HU-ING-04).
	MaxRepoMB int `yaml:"max_repo_mb" json:"max_repo_mb"`
	// MemoryMB, CPUs and PIDs limit each container of the sandbox (HU-EJE-09); 0 means the default.
	MemoryMB int     `yaml:"memory_mb" json:"memory_mb"`
	CPUs     float64 `yaml:"cpus" json:"cpus"`
	PIDs     int     `yaml:"pids" json:"pids"`
}

// Defaults of the container limits.
const (
	DefaultMemoryMB = 1024
	DefaultCPUs     = 2.0
	DefaultPIDs     = 512
)

// ContainerLimits returns the limits of each container with the defaults applied.
func (c Config) ContainerLimits() (memoryMB int, cpus float64, pids int) {
	memoryMB, cpus, pids = c.Limits.MemoryMB, c.Limits.CPUs, c.Limits.PIDs
	if memoryMB <= 0 {
		memoryMB = DefaultMemoryMB
	}
	if cpus <= 0 {
		cpus = DefaultCPUs
	}
	if pids <= 0 {
		pids = DefaultPIDs
	}
	return memoryMB, cpus, pids
}

// MaxRepoBytes returns the repository size limit in bytes, with the default applied.
func (c Config) MaxRepoBytes() int64 {
	mb := c.Limits.MaxRepoMB
	if mb <= 0 {
		mb = DefaultMaxRepoMB
	}
	return int64(mb) << 20
}

// Loaded is the result of reading a configuration file.
type Loaded struct {
	// Config is the decoded configuration with defaults applied.
	Config Config
	// Warnings are the unknown fields and secret-shaped values found; they do not stop the run.
	Warnings []Warning
	// Found is false when the file does not exist and Config holds the defaults.
	Found bool
}

// Path returns the configuration file of the repository at root.
func Path(root string) string { return filepath.Join(root, Dir, FileName) }

// Default returns the configuration used when the repository has no config.yml.
func Default() Config {
	return Config{Version: FormatVersion, Language: DefaultLanguage}
}

// Load reads and validates the file at path. A missing file is not an error: it returns Default()
// with Found false. A file that does not satisfy the schema fails with a *ValidationError.
func Load(path string) (Loaded, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Loaded{Config: Default()}, nil
	}
	if err != nil {
		return Loaded{}, fmt.Errorf("%w: %w", ErrRead, err)
	}
	loaded, err := Parse(data)
	if err != nil {
		return Loaded{}, err
	}
	loaded.Found = true
	return loaded, nil
}

// Parse validates and decodes the content of a configuration file.
func Parse(data []byte) (Loaded, error) {
	doc, err := parseTree(data)
	if err != nil {
		return Loaded{}, err
	}
	warnings, err := validate(doc)
	if err != nil {
		return Loaded{}, err
	}
	var cfg Config
	if doc.root != nil {
		if err := doc.root.Decode(&cfg); err != nil {
			return Loaded{}, invalid(Issue{Line: doc.root.Line, Message: err.Error()})
		}
	}
	warnings = append(warnings, findSecrets(doc)...)
	sortWarnings(warnings)
	return Loaded{Config: cfg.withDefaults(), Warnings: warnings}, nil
}

func (c Config) withDefaults() Config {
	if c.Language == "" {
		c.Language = DefaultLanguage
	}
	if c.LLM.APIKeyEnv == "" {
		switch c.LLM.Provider {
		case llm.ProviderAnthropic:
			c.LLM.APIKeyEnv = DefaultAnthropicKeyEnv
		case llm.ProviderOpenAI:
			c.LLM.APIKeyEnv = DefaultOpenAIKeyEnv
		}
	}
	return c
}

// Hash returns the hex SHA-256 of the canonical form of the configuration: its JSON encoding with a
// fixed field order and sorted map keys. It is one component of the analysis key (HU-ING-03).
func (c Config) Hash() string {
	data, err := json.Marshal(c)
	if err != nil {
		// Config holds only strings, integers, slices and string-keyed maps: encoding cannot fail.
		data = []byte(fmt.Sprintf("%#v", c))
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// LLMConfig maps the llm and budget sections to the gateway configuration. The gateway resolves
// llm.TierFast to FastModel and falls back to Model when it is empty (CA-CLI-01.7).
func (c Config) LLMConfig() llm.Config {
	return llm.Config{
		Provider:  c.LLM.Provider,
		Model:     c.LLM.Model,
		FastModel: c.LLM.FastModel,
		BaseURL:   c.LLM.BaseURL,
		APIKeyEnv: c.LLM.APIKeyEnv,
		Agent:     c.LLM.Agent,
		Budget:    llm.Budget{RunTokens: c.Budget.RunTokens, StageTokens: c.Budget.StageTokens},
		Retry:     llm.RetryPolicy{AttemptTimeout: time.Duration(c.LLM.TimeoutSeconds) * time.Second},
	}
}

// ModelFor returns the model name that a stage asking for tier gets: llm.fast_model for the fast
// tier when it is set, llm.model otherwise (CA-CLI-01.7).
func (c Config) ModelFor(tier llm.Tier) string {
	if tier == llm.TierFast && c.LLM.FastModel != "" {
		return c.LLM.FastModel
	}
	return c.LLM.Model
}

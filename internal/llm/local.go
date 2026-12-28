package llm

import (
	"net"
	"net/url"
	"strings"
	"time"
)

// Agent modes of llm.agent: whether the free agent, which writes its own steps, is used.
const (
	// AgentAuto uses the free agent only with models that are not local: a small model copies the examples of its
	// instructions instead of writing its own steps.
	AgentAuto = "auto"
	// AgentAlways uses it with any model.
	AgentAlways = "always"
	// AgentNever never uses it; the short questions, as choosing a repair, are still asked.
	AgentNever = "never"
)

// DefaultLocalAttemptTimeout bounds each call to a model of the own machine, which runs on its processor: about 110
// tokens are read and 10 written each second.
const DefaultLocalAttemptTimeout = 10 * time.Minute

// IsLocal reports whether a base URL is a server of the own machine, as Ollama or llama.cpp: no key is needed and
// the code does not leave it.
func IsLocal(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// FreeAgent reports whether the free agent may be used with this configuration (llm.agent).
func (c Config) FreeAgent() bool {
	switch c.Agent {
	case AgentAlways:
		return true
	case AgentNever:
		return false
	}
	return c.Provider != ProviderOpenAI || !IsLocal(c.BaseURL)
}

// EffectiveConfig returns cfg with the defaults that New applies.
func EffectiveConfig(cfg Config) Config { return cfg.withDefaults() }

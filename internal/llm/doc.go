// Package llm is the LLM gateway (HU-LLM-01 to HU-LLM-05, ADR-010).
//
// Every module that needs a language model talks to the [Gateway] interface. The gateway hides the
// provider (Anthropic or any OpenAI-compatible server, CA-LLM-01.1 and CA-LLM-01.2), picks the fast
// or strong model for the requested [Tier] (D-03, CA-CLI-01.7), validates structured output against a
// JSON Schema with bounded retries (CA-LLM-02.1, CA-LLM-02.2), enforces the token budget per run and
// per stage (CA-LLM-03.1, CA-LLM-03.2), retries transient provider failures with exponential backoff
// and jitter (CA-LLM-04.1 to CA-LLM-04.3) and reports the usage of every call to an injected
// [UsageRecorder].
//
// The API key is only read from the environment variable named in [Config.APIKeyEnv]; it is never
// logged nor stored. Deterministic tests use the fake provider in package llmtest (HU-LLM-05).
package llm

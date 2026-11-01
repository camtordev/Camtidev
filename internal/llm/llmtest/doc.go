// Package llmtest holds deterministic test doubles for the LLM gateway (HU-LLM-05): a fake provider
// with responses recorded per prompt and configurable failures (errors, invalid JSON, delays), a
// controllable clock, a recording sleeper and a usage recorder. Nothing here uses the network, the
// real time or a real model.
package llmtest

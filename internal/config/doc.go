// Package config reads the project configuration file .camtidev/config.yml (HU-CLI-04).
//
// The file is parsed into YAML nodes to keep line numbers, validated against
// schemas/config.schema.json (an embedded copy kept identical by a test) and decoded into Config.
// Validation errors carry the line and the field (CA-CLI-04.2); unknown fields (CA-CLI-04.3) and
// secret-shaped values (CA-CLI-04.4) are returned as warnings and do not stop the run.
//
// The LLM key is never part of the file: llm.api_key_env names the environment variable that holds
// it. Config.LLMConfig maps the file to the gateway configuration, where an absent llm.fast_model
// falls back to llm.model (CA-CLI-01.7).
package config

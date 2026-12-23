// Package brain builds the brain of an analyzed system: a typed graph of its screens, fields, rules, guards,
// roles and navigation, taken from the published model and the exploration report, and packs it in a .bto
// file that any LLM or chatbot can query (docs/cerebros/formato-bto.md).
//
// The brain is derived data: the published model stays the source of truth and the brain is rebuilt from it.
// It never holds credentials, screenshots nor source text, only "path:line" references to the code.
package brain

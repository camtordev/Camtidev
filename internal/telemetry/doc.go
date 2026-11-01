// Package telemetry provides the structured logs and the LLM usage accounting of Camtidev.
//
// Logs are JSON, one object per line, with time, level, stage and message, and every
// secret-shaped value is masked before it reaches the output (HU-ORQ-04, AM-11).
//
// Usage is recorded once per LLM call with its stage or client session, model, tokens and
// estimated cost from configured prices (HU-OBS-01). Records are kept by a UsageStore: a JSON
// per line file in the workspace for the CLI; the replica server will add a SQLite store
// behind the same interface. Aggregate builds the cost report (HU-OBS-02) and Alerter warns
// when consumption reaches a threshold of the daily limit (HU-OBS-03).
package telemetry

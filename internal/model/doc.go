// Package model is the central contract of Camtidev: the system model with entities (screens,
// states, elements, fields, rules, actions, transitions, flows, integrations), the facts that
// sources assert about them with evidence and origin, and the discrepancies found between sources.
//
// The package reconciles facts by source rank (Builder), persists the model as canonical JSON with
// one file per collection plus manifest.json (Store), validates every artifact against the JSON
// Schema in schemas/model, and answers the queries of the agent (Query). Identifiers are the
// entity prefix plus the first 12 hexadecimal characters of the SHA-256 of the natural key, so an
// unchanged entity keeps its ID between commits.
//
// The package imports no other domain module.
package model

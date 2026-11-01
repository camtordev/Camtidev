// Package pipeline runs the generation stages in a guaranteed order and passes artifacts between them on disk
// (ADR-021).
//
// Each stage implements [Stage]: a name, the artifacts it reads, the artifacts it writes and its execution.
// The [Orchestrator] knows no stage logic. It refuses to start a stage whose input artifacts are missing
// (CA-ORQ-02.2), records every output in a per-stage manifest with its format version and SHA-256
// (CA-ORQ-02.1), skips stages whose manifest is still valid and reruns from a clean directory any stage left
// half-done (CA-ORQ-03.1, CA-ORQ-03.2).
//
// Progress is published as [Event] values to an injected [EventSink] and persisted in run.json as a
// [RunStatus] (CA-ORQ-01.1, CA-ORQ-01.2). Timestamps only live in run.json, never in canonical artifacts or
// manifests.
//
// Workspace layout (see [Workspace]):
//
//	<cache>/camtidev/<analysis key>/
//	├── run.json             run status with timestamps
//	├── logs/<stage>.log     JSON-lines log of each stage
//	└── <stage>/             artifacts of the stage
//	    └── .manifest.json   format versions and hashes of the outputs and inputs
package pipeline

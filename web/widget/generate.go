// Package widget holds the TypeScript sources of the agent widget (Preact, Driver.js, markdown-it
// and DOMPurify) and the generator that bundles them with the esbuild Go API (ADR-019, D-02).
//
// Run `npm ci` in this folder and then `go generate ./web/widget/...`. The bundle is written to
// internal/replica/assets, where the replica server embeds it with go:embed; it is committed so
// `go build` works without Node.
package widget

//go:generate go run ./build

// Package i18n loads the translation catalogs shared by the CLI and the replica server (D-01).
//
// Each language is one flat YAML file named after its language code (es.yaml, en.yaml, ...).
// Adding a file adds a language without code changes (CA-CLI-06.3). The package does not import
// any other domain module.
package i18n

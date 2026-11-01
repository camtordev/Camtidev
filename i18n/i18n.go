package i18n

import (
	"embed"
	"io/fs"
)

// files holds the translation files. go:embed requires a package-level variable; it is read-only
// and only reachable through Files.
//
//go:embed *.yaml
var files embed.FS

// Files returns the embedded translation files, one per language, at the root of the file system.
func Files() fs.FS {
	return files
}

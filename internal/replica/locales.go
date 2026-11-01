package replica

import (
	"embed"
	"io/fs"
)

// locales holds the es and en texts of the replica, the widget and the agent, loaded with
// internal/i18n. They live here and not in i18n/ because cmd/camtidev-replica may only depend on
// the modules of its dependency rule (see docs/bitacora/replica.md).
//
//go:embed locales/*.yaml
var locales embed.FS

// Locales returns the translation files, one per language, at the root of the file system.
func Locales() fs.FS {
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		return locales
	}
	return sub
}

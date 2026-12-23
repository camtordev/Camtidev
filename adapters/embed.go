// Package adapters embeds the declarative rules of bunji: how to recognize a stack and, later, how to read the
// routes and validations of each framework. The rules are data, not code (ADR-013); a rule file can be added
// without touching Go.
package adapters

import (
	"embed"
	"io/fs"
)

//go:embed stack introspection laravel spring react
var files embed.FS

// Files returns the embedded rules; the stack rules are in the stack folder and the route listings of the
// frameworks without an adapter in the introspection folder.
func Files() fs.FS { return files }

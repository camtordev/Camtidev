// Package simulators embeds the catalog of external service simulators (HU-SIM-01).
package simulators

import "embed"

// FS holds the simulator definitions, one YAML file per service.
//
//go:embed *.yaml
var FS embed.FS

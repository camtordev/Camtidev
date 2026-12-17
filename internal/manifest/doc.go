// Package manifest describes a package of Bunji: its version and the hash of each component, so a
// deployment can check that the package is the one the dev reviewed (HU-EMP-01). The packager writes it and
// bunji-replica verifies it at start.
package manifest

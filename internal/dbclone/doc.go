// Package dbclone makes a database template once and clones it per session in milliseconds (HU-DAT-05, ADR-028).
// It is shared by the CLI (seed) and the replica server, so it imports no module of the domain: the caller gives the
// way to run a command in the database container and a clock.
package dbclone

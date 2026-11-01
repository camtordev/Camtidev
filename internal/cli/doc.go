// Package cli implements the camtidev command line: the Cobra command tree, the documented exit
// codes, the machine-readable --json output and the progress printer (HU-CLI-05), with every
// message translated through an injected catalog (HU-CLI-06).
//
// In H1 only status and cost have behavior; init, generate, review and package answer with a
// translated "not implemented yet" error and exit code 1.
package cli

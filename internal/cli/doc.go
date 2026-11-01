// Package cli implements the camtidev command line: the Cobra command tree, the documented exit
// codes, the machine-readable --json output and the progress printer (HU-CLI-05), with every
// message translated through an injected catalog (HU-CLI-06).
//
// generate loads .camtidev/config.yml (HU-CLI-04), identifies the local repository and runs the
// pipeline in the workspace of its analysis key (HU-CLI-03); status and cost read the workspaces of
// the user cache. init, review and package answer with a translated "not implemented yet" error and
// exit code 1, as generate does when no Generator is injected.
package cli

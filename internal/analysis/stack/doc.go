// Package stack detects the stack of a project from declarative rules (HU-ANA-01): manifests, dependencies and
// lockfiles for components, signals in dependencies, configuration and compose files for database engines, and
// compose and devcontainer files for containers. The rules are YAML under adapters/stack; the evidence of every
// finding is the file that shows it.
package stack

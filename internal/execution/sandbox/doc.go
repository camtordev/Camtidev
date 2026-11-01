// Package sandbox runs a recipe in Docker: it builds components with the pinned Railpack CLI,
// renders the compose files, starts and stops the containers with the docker compose CLI, generates
// the environment of each component and checks that the system answers (HU-EJE-01, HU-EJE-02,
// HU-EJE-06).
//
// Every container carries the label camtidev.run=<run id>. The project's own compose file is never
// modified: a generated override file sits next to it in the workspace.
package sandbox

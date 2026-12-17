// Package pack builds the package of a reviewed generation and deploys it (HU-EMP-01 to 05).
//
// A package is a folder with compose.yml (the system, its database and the replica server, every image by
// digest), the published model, the data template, recipe.yml, a default deploy.yml and manifest.json. A
// deployment keeps deploy.yml and the replica state outside the versions, so an upgrade or a rollback only
// changes the active version.
package pack

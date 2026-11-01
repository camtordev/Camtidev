// Package recipe holds the reproducible description of how a project is built and started in the
// sandbox (HU-EJE-05).
//
// A recipe is YAML (recipe.yml) validated against schemas/recipe.schema.json, an embedded copy kept
// identical by a test. LockHash hashes the dependency files of the project; a recipe whose lock hash
// differs from the current one is stale and must be revalidated (CA-EJE-05.3).
package recipe

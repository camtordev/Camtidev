// Package execution starts the analyzed system in isolated containers and produces a reproducible
// recipe (step 5 of the pipeline).
//
// Runner.Prepare runs the cascade (package cascade): a valid saved recipe, the compose file of the
// project, Railpack and the assisted flow. The system it verifies stays running, so Runner.Start
// returns it without starting it twice; Runner.Stop removes its containers, networks and volumes.
// Subpackages: recipe (recipe.yml, schema and lock hash), sandbox (Docker, Railpack, environment and
// health check) and cascade (decision order and questions).
package execution

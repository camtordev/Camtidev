package analysis

import (
	"path"
	"slices"
)

// EnvExamples are the names of the files that show the variables of a project without their secrets, the usual one
// first. The ones that start with ".env." and are not .env.example never reach the copy of the project (CA-ING-01.2),
// so they only count where the sources are read in place (see BL-014).
var EnvExamples = []string{".env.example", ".env.sample", ".env.dist", ".env.template", "env.example", "env.sample",
	"env.dist", "env.template", ".env-example", ".env-sample", ".env_example", ".env_sample", "example.env",
	"sample.env"}

// IsEnvExample reports whether the base name of a file is one of EnvExamples.
func IsEnvExample(file string) bool { return slices.Contains(EnvExamples, path.Base(file)) }
